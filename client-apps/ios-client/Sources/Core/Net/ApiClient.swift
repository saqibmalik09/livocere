import Foundation

/// Supplies a valid access token and knows how to renew one. Implemented by
/// `SessionManager`; an interface so the transport has no knowledge of where sessions
/// live and can be exercised without one.
/// `Sendable` because the transport is an actor and holds a reference to it; the
/// conformer is a `@MainActor` class, which satisfies this implicitly.
protocol TokenSource: AnyObject, Sendable {
    /// A token believed valid, refreshing proactively if it is about to expire.
    func accessToken() async -> String?

    /// Called after a 401. Returns a new token, or nil when the refresh window is
    /// over. Implementations must collapse concurrent callers into one network call.
    func renew(staleToken: String?) async -> String?
}

/// The HTTP transport. One instance for the whole app.
///
/// Responsibilities, and deliberately nothing else:
///  - build the request, attach the bearer token
///  - decode the fixed envelope into `ApiResponse`
///  - turn transport failures into envelopes rather than thrown errors
///  - on 401, renew once through `TokenSource` and replay the request
actor ApiClient {
    private let baseURL: String
    private let userAgent: String
    private let session: URLSession
    private let decoder: JSONDecoder

    private weak var tokens: TokenSource?

    init(baseURL: String, userAgent: String) {
        self.baseURL = baseURL.hasSuffix("/") ? String(baseURL.dropLast()) : baseURL
        self.userAgent = userAgent

        let configuration = URLSessionConfiguration.default
        configuration.timeoutIntervalForRequest = 20
        configuration.timeoutIntervalForResource = 40
        configuration.waitsForConnectivity = false
        // The envelope is the cache story: auth responses must never be replayed from
        // a URL cache, and the two cacheable reads set Cache-Control themselves.
        configuration.requestCachePolicy = .reloadIgnoringLocalCacheData
        configuration.httpAdditionalHeaders = ["Accept": "application/json"]
        self.session = URLSession(configuration: configuration)

        let decoder = JSONDecoder()
        // The server sends snake_case payload keys and camelCase envelope keys.
        // This strategy leaves keys without underscores untouched, so `statusCode`
        // and `full_name` both decode with one decoder.
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        self.decoder = decoder
    }

    func bind(tokens: TokenSource) {
        self.tokens = tokens
    }

    // MARK: - Requests

    func get<T: Decodable>(
        _ path: String,
        query: [String: String] = [:],
        authenticated: Bool = false,
        as type: T.Type
    ) async -> ApiResponse<T> {
        await send(method: "GET", path: path, query: query, body: nil,
                   authenticated: authenticated, retries: 1, as: type)
    }

    func post<T: Decodable>(
        _ path: String,
        body: [String: Any],
        authenticated: Bool = false,
        as type: T.Type
    ) async -> ApiResponse<T> {
        await send(method: "POST", path: path, query: [:], body: body,
                   authenticated: authenticated, retries: 0, as: type)
    }

    @discardableResult
    func post(
        _ path: String,
        body: [String: Any],
        authenticated: Bool = false
    ) async -> ApiResponse<EmptyPayload> {
        await post(path, body: body, authenticated: authenticated, as: EmptyPayload.self)
    }

    private func send<T: Decodable>(
        method: String,
        path: String,
        query: [String: String],
        body: [String: Any]?,
        authenticated: Bool,
        retries: Int,
        as type: T.Type
    ) async -> ApiResponse<T> {
        guard !baseURL.isEmpty else {
            return .failure(0, "not_configured", "This build has no server configured.")
        }

        var bearer: String?
        if authenticated {
            bearer = await tokens?.accessToken()
            if bearer == nil { return .sessionExpired }
        }

        var attempt = 0
        while true {
            let raw = await execute(method: method, path: path, query: query,
                                   body: body, bearer: bearer)

            // A 401 on an authenticated call means the access token died early —
            // revoked, or rotated by another device. Renew once and replay; a second
            // 401 is a real dead end, not something to loop on.
            if raw.status == 401, authenticated, attempt == 0 {
                guard let renewed = await tokens?.renew(staleToken: bearer) else {
                    return .sessionExpired
                }
                bearer = renewed
                attempt += 1
                continue
            }

            // Retry idempotent reads once on a transport failure; never a POST, which
            // may already have created an account or consumed a one-time code.
            if raw.status == Self.transportStatus, attempt < retries {
                attempt += 1
                continue
            }

            return decode(raw, as: type)
        }
    }

    private func decode<T: Decodable>(_ raw: RawResponse, as type: T.Type) -> ApiResponse<T> {
        if raw.status == Self.transportStatus {
            return raw.timedOut ? .timedOut : .offline
        }
        guard let envelope = try? decoder.decode(ApiEnvelope.self, from: raw.body) else {
            return .failure(raw.status, ApiResponse<T>.Code.malformed,
                            "The server sent something unexpected. Try again.")
        }

        let statusCode = envelope.statusCode ?? raw.status
        let message = envelope.message ?? ""
        if envelope.error ?? (raw.status >= 400) {
            let code = (envelope.code?.isEmpty == false) ? envelope.code! : "error"
            return .failure(statusCode, code,
                            message.isEmpty ? "Something went wrong. Try again." : message)
        }

        // `data` is always an object, so decoding it separately keeps a payload change
        // from taking down the envelope parse.
        guard let payload = try? decoder.decode(DataWrapper<T>.self, from: raw.body) else {
            return .failure(statusCode, ApiResponse<T>.Code.malformed,
                            "The server sent something unexpected. Try again.")
        }
        return .success(statusCode, message, payload.data)
    }

    private func execute(
        method: String,
        path: String,
        query: [String: String],
        body: [String: Any]?,
        bearer: String?
    ) async -> RawResponse {
        guard let url = buildURL(path: path, query: query) else {
            return RawResponse(status: Self.transportStatus, body: Data(), timedOut: false)
        }

        var request = URLRequest(url: url)
        request.httpMethod = method
        request.setValue(userAgent, forHTTPHeaderField: "User-Agent")
        if let bearer {
            request.setValue("Bearer \(bearer)", forHTTPHeaderField: "Authorization")
        }
        if let body {
            request.setValue("application/json; charset=utf-8", forHTTPHeaderField: "Content-Type")
            request.httpBody = try? JSONSerialization.data(withJSONObject: body)
        }

        do {
            let (data, response) = try await session.data(for: request)
            let status = (response as? HTTPURLResponse)?.statusCode ?? 0
            return RawResponse(status: status, body: data, timedOut: false)
        } catch let error as URLError {
            let timedOut = error.code == .timedOut
            return RawResponse(status: Self.transportStatus, body: Data(), timedOut: timedOut)
        } catch {
            return RawResponse(status: Self.transportStatus, body: Data(), timedOut: false)
        }
    }

    private func buildURL(path: String, query: [String: String]) -> URL? {
        let suffix = path.hasPrefix("/") ? path : "/\(path)"
        guard var components = URLComponents(string: baseURL + suffix) else { return nil }
        if !query.isEmpty {
            components.queryItems = query.map { URLQueryItem(name: $0.key, value: $0.value) }
        }
        return components.url
    }

    private struct RawResponse {
        let status: Int
        let body: Data
        let timedOut: Bool
    }

    private struct DataWrapper<T: Decodable>: Decodable {
        let data: T
    }

    private static let transportStatus = -1
}
