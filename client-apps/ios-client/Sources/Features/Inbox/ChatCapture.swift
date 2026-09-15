import SwiftUI
import AVFoundation
import UniformTypeIdentifiers
import UIKit

struct MediaPicker: UIViewControllerRepresentable {
    var source: UIImagePickerController.SourceType
    var onPick: (URL) -> Void
    @Environment(\.presentationMode) private var presentation

    func makeCoordinator() -> Coordinator { Coordinator(self) }

    func makeUIViewController(context: Context) -> UIImagePickerController {
        let p = UIImagePickerController()
        p.delegate = context.coordinator
        p.sourceType = UIImagePickerController.isSourceTypeAvailable(source) ? source : .photoLibrary
        p.mediaTypes = ["public.image", "public.movie"]
        p.allowsEditing = false
        return p
    }

    func updateUIViewController(_ uiViewController: UIImagePickerController, context: Context) {}

    final class Coordinator: NSObject, UINavigationControllerDelegate, UIImagePickerControllerDelegate {
        let parent: MediaPicker
        init(_ parent: MediaPicker) { self.parent = parent }
        func imagePickerControllerDidCancel(_ picker: UIImagePickerController) {
            parent.presentation.wrappedValue.dismiss()
        }
        func imagePickerController(_ picker: UIImagePickerController, didFinishPickingMediaWithInfo info: [UIImagePickerController.InfoKey: Any]) {
            if let url = info[.imageURL] as? URL ?? info[.mediaURL] as? URL {
                parent.onPick(url)
            } else if let image = info[.originalImage] as? UIImage, let data = image.jpegData(compressionQuality: 0.82) {
                let url = FileManager.default.temporaryDirectory.appendingPathComponent("cap_\(UUID().uuidString).jpg")
                try? data.write(to: url, options: .atomic)
                parent.onPick(url)
            }
            parent.presentation.wrappedValue.dismiss()
        }
    }
}

struct DocumentPick: UIViewControllerRepresentable {
    var onPick: (URL) -> Void
    @Environment(\.presentationMode) private var presentation

    func makeCoordinator() -> Coord { Coord(self) }
    func makeUIViewController(context: Context) -> UIDocumentPickerViewController {
        let p = UIDocumentPickerViewController(forOpeningContentTypes: [.item], asCopy: true)
        p.delegate = context.coordinator
        return p
    }
    func updateUIViewController(_ uiViewController: UIDocumentPickerViewController, context: Context) {}
    final class Coord: NSObject, UIDocumentPickerDelegate {
        let parent: DocumentPick
        init(_ parent: DocumentPick) { self.parent = parent }
        func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) {
            if let u = urls.first { parent.onPick(u) }
            parent.presentation.wrappedValue.dismiss()
        }
        func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) {
            parent.presentation.wrappedValue.dismiss()
        }
    }
}

final class VoiceRecorder {
    private var rec: AVAudioRecorder?
    private var file: URL?

    func start() -> Bool {
        let session = AVAudioSession.sharedInstance()
        do {
            try session.setCategory(.playAndRecord, mode: .default, options: [.defaultToSpeaker])
            try session.setActive(true)
            let url = FileManager.default.temporaryDirectory.appendingPathComponent("voice_\(UUID().uuidString).m4a")
            let rec = try AVAudioRecorder(url: url, settings: [
                AVFormatIDKey: Int(kAudioFormatMPEG4AAC),
                AVSampleRateKey: 44100,
                AVNumberOfChannelsKey: 1,
                AVEncoderBitRateKey: 96000,
            ])
            rec.record()
            self.rec = rec
            self.file = url
            return true
        } catch {
            return false
        }
    }

    func stop() -> URL? {
        rec?.stop()
        rec = nil
        let out = file
        file = nil
        return out
    }

    func cancel() {
        rec?.stop()
        rec = nil
        if let file { try? FileManager.default.removeItem(at: file) }
        file = nil
    }
}

struct CameraPreview: UIViewRepresentable {
    var front: Bool
    var enabled: Bool

    func makeUIView(context: Context) -> PreviewView {
        let v = PreviewView()
        if enabled { v.start(front: front) }
        return v
    }

    func updateUIView(_ uiView: PreviewView, context: Context) {
        if enabled { uiView.start(front: front) } else { uiView.stop() }
    }

    static func dismantleUIView(_ uiView: PreviewView, coordinator: ()) {
        uiView.stop()
    }

    final class PreviewView: UIView {
        private let session = AVCaptureSession()
        private var started = false
        override class var layerClass: AnyClass { AVCaptureVideoPreviewLayer.self }
        var preview: AVCaptureVideoPreviewLayer { layer as! AVCaptureVideoPreviewLayer }

        func start(front: Bool) {
            if started { return }
            preview.videoGravity = .resizeAspectFill
            preview.session = session
            DispatchQueue.global(qos: .userInitiated).async { [weak self] in
                guard let self else { return }
                self.session.beginConfiguration()
                self.session.inputs.forEach { self.session.removeInput($0) }
                let pos: AVCaptureDevice.Position = front ? .front : .back
                if let device = AVCaptureDevice.default(.builtInWideAngleCamera, for: .video, position: pos),
                   let input = try? AVCaptureDeviceInput(device: device),
                   self.session.canAddInput(input) {
                    self.session.addInput(input)
                }
                self.session.commitConfiguration()
                self.session.startRunning()
                self.started = true
            }
        }

        func stop() {
            DispatchQueue.global(qos: .userInitiated).async { [weak self] in
                self?.session.stopRunning()
                self?.started = false
            }
        }
    }
}

struct LocalThumb: View {
    let url: URL?
    let fallback: UInt32
    @State private var image: UIImage?

    var body: some View {
        ZStack {
            Color(rgb: fallback).opacity(0.35)
            if let image {
                Image(uiImage: image).resizable().scaledToFill()
            }
        }
        .onAppear {
            guard let url, image == nil else { return }
            DispatchQueue.global(qos: .userInitiated).async {
                let decoded = UIImage(contentsOfFile: url.path)
                DispatchQueue.main.async { image = decoded }
            }
        }
    }
}
