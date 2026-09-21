import Foundation

/// A resumable upload session as the server sees it.
struct UploadSession: Decodable, Equatable {
    var id: Int64 = 0
    var chunkSize: Int = 0
    var parts: Int = 0
    var received: Set<Int> = []
    /// open · done · aborted · expired
    var state: String = "open"
    var postId: Int64 = 0

    private enum CodingKeys: String, CodingKey { case id, chunkSize, parts, received, state, postId }

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = Self.int64(c, .id)
        chunkSize = (try? c.decode(Int.self, forKey: .chunkSize)) ?? 0
        parts = (try? c.decode(Int.self, forKey: .parts)) ?? 0
        received = Set((try? c.decode([Int].self, forKey: .received)) ?? [])
        state = (try? c.decode(String.self, forKey: .state)) ?? "open"
        postId = Self.int64(c, .postId)
    }

    /// Ids are strings on the wire (snowflakes exceed JS precision); accept both.
    fileprivate static func int64(_ c: KeyedDecodingContainer<CodingKeys>, _ k: CodingKeys) -> Int64 {
        if let s = try? c.decode(String.self, forKey: k) { return Int64(s) ?? 0 }
        return (try? c.decode(Int64.self, forKey: k)) ?? 0
    }
}

/// One produced file. `key` is relative; prefix with `MediaConfig.baseURL`.
struct Rendition: Decodable, Equatable {
    var key: String = ""
    var mime: String = ""
    var width: Int = 0
    var height: Int = 0
    var bytes: Int64 = 0
    var kbps: Int = 0

    private enum CodingKeys: String, CodingKey { case key, mime, w, h, bytes, kbps }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        key = (try? c.decode(String.self, forKey: .key)) ?? ""
        mime = (try? c.decode(String.self, forKey: .mime)) ?? ""
        width = (try? c.decode(Int.self, forKey: .w)) ?? 0
        height = (try? c.decode(Int.self, forKey: .h)) ?? 0
        bytes = (try? c.decode(Int64.self, forKey: .bytes)) ?? 0
        kbps = (try? c.decode(Int.self, forKey: .kbps)) ?? 0
    }
}

/// A post: what the author sees while it processes and what the feed plays.
struct PostData: Decodable, Equatable {
    var id: Int64 = 0
    var kind: String = ""
    /// processing · live · failed · hidden · removed
    var state: String = "processing"
    var caption: String = ""
    var visibility: String = "public"
    var createdAt: String = ""
    var mediaState: String = ""
    var width: Int = 0
    var height: Int = 0
    var durationMs: Int = 0
    var renditions: [String: Rendition] = [:]
    var error: String = ""

    var isLive: Bool { state == "live" }
    var isFailed: Bool { state == "failed" }

    /// Best still for a grid cell.
    var thumbKey: String? {
        renditions["thumb"]?.key ?? renditions["poster"]?.key ?? renditions["md"]?.key
    }

    private enum CodingKeys: String, CodingKey { case id, kind, state, caption, visibility, createdAt, media }
    private enum MediaKeys: String, CodingKey { case state, w, h, durationMs, renditions, error }

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        if let s = try? c.decode(String.self, forKey: .id) { id = Int64(s) ?? 0 } else { id = (try? c.decode(Int64.self, forKey: .id)) ?? 0 }
        kind = (try? c.decode(String.self, forKey: .kind)) ?? ""
        state = (try? c.decode(String.self, forKey: .state)) ?? "processing"
        caption = (try? c.decode(String.self, forKey: .caption)) ?? ""
        visibility = (try? c.decode(String.self, forKey: .visibility)) ?? "public"
        createdAt = (try? c.decode(String.self, forKey: .createdAt)) ?? ""
        if let m = try? c.nestedContainer(keyedBy: MediaKeys.self, forKey: .media) {
            mediaState = (try? m.decode(String.self, forKey: .state)) ?? ""
            width = (try? m.decode(Int.self, forKey: .w)) ?? 0
            height = (try? m.decode(Int.self, forKey: .h)) ?? 0
            durationMs = (try? m.decode(Int.self, forKey: .durationMs)) ?? 0
            renditions = (try? m.decode([String: Rendition].self, forKey: .renditions)) ?? [:]
            error = (try? m.decode(String.self, forKey: .error)) ?? ""
        }
    }
}

/// Everything the client declares before the first byte.
struct UploadDeclaration {
    let idem: String
    let kind: String // video | image
    let mime: String
    let size: Int64
    let width: Int
    let height: Int
    let durationMs: Int
    let capturedAt: String? // RFC3339 or nil
}

/// The post form.
struct PostForm: Equatable, Codable {
    var caption: String
    var visibility: String = "public"
    var allowComments: Bool = true
    var allowDuet: Bool = true
}

private struct UploadEnvelope: Decodable { let upload: UploadSession }
private struct PostEnvelope: Decodable { let post: PostData }

/// Typed media endpoints. The upload protocol is: `open` → `putPart` for every
/// part (parallel, any order, retried individually) → `complete`. `status` is the
/// resume read after a relaunch.
struct MediaApi {
    let api: ApiClient

    func open(_ d: UploadDeclaration) async -> ApiResponse<UploadSession> {
        var body: [String: Any] = [
            "idem": d.idem, "kind": d.kind, "mime": d.mime, "size": d.size,
            "width": d.width, "height": d.height, "duration_ms": d.durationMs,
        ]
        body["captured_at"] = d.capturedAt ?? NSNull()
        return await api.post("/v1/media/uploads", body: body, authenticated: true, as: UploadEnvelope.self)
            .map(\.upload)
    }

    func status(_ id: Int64) async -> ApiResponse<UploadSession> {
        await api.get("/v1/media/uploads/\(id)", authenticated: true, as: UploadEnvelope.self).map(\.upload)
    }

    func putPart(_ id: Int64, n: Int, bytes: Data, sha256Hex: String) async -> ApiResponse<UploadSession> {
        await api.putBytes("/v1/media/uploads/\(id)/parts/\(n)", body: bytes, sha256Hex: sha256Hex,
                           as: UploadEnvelope.self).map(\.upload)
    }

    func complete(_ id: Int64, form: PostForm) async -> ApiResponse<PostData> {
        await api.post(
            "/v1/media/uploads/\(id)/complete",
            body: [
                "caption": form.caption, "visibility": form.visibility,
                "allow_comments": form.allowComments, "allow_duet": form.allowDuet,
            ],
            authenticated: true, as: PostEnvelope.self
        ).map(\.post)
    }

    @discardableResult
    func abort(_ id: Int64) async -> ApiResponse<EmptyPayload> {
        await api.post("/v1/media/uploads/\(id)/abort", body: [:], authenticated: true)
    }

    func post(_ id: Int64) async -> ApiResponse<PostData> {
        await api.get("/v1/posts/\(id)", authenticated: true, as: PostEnvelope.self).map(\.post)
    }

    func mine(before: Int64 = 0, limit: Int = 24) async -> ApiResponse<[PostData]> {
        var query = ["limit": String(limit)]
        if before > 0 { query["before"] = String(before) }
        return await api.get("/v1/posts/mine", query: query, authenticated: true,
                             as: ItemsResponse<PostData>.self).map(\.items)
    }
}
