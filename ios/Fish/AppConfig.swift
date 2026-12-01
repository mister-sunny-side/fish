import Foundation

enum AppConfig {
    /// Where the Fish server lives.
    ///
    /// Set at build time by the `FISH_BASE_URL` build setting (see
    /// `ios/Config.xcconfig`), which lands in Info.plist as `FishBaseURL`.
    static let baseURL: URL = {
        guard
            let string = Bundle.main.object(forInfoDictionaryKey: "FishBaseURL") as? String,
            let url = URL(string: string),
            url.scheme != nil,
            url.host != nil
        else {
            fatalError("FishBaseURL in Info.plist is missing or not a URL. Check FISH_BASE_URL in ios/Config.xcconfig or ios/Local.xcconfig.")
        }
        return url
    }()

    /// The server's copy of the navigation rules. The path must match
    /// `pathconfig.RemotePath` in the Go server.
    static let remotePathConfigurationURL = baseURL.appendingPathComponent("configurations/ios_v1.json")
}
