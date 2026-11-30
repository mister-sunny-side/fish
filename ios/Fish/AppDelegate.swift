import HotwireNative
import UIKit

@main
final class AppDelegate: UIResponder, UIApplicationDelegate {
    func application(
        _ application: UIApplication,
        didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]?
    ) -> Bool {
        // Hotwire must be configured before the first URL is routed.
        configureHotwire()
        return true
    }

    func application(
        _ application: UIApplication,
        configurationForConnecting connectingSceneSession: UISceneSession,
        options: UIScene.ConnectionOptions
    ) -> UISceneConfiguration {
        UISceneConfiguration(name: "Default Configuration", sessionRole: connectingSceneSession.role)
    }

    private func configureHotwire() {
        // Navigation rules (which URLs open as modals, and so on).
        //
        // The copy bundled at build time applies immediately, so the first
        // launch works offline. The server's copy is then fetched, applied
        // and cached, which lets navigation change with a server deploy.
        // Both are the same file: pathconfig/ios_v1.json.
        guard let bundledPathConfiguration = Bundle.main.url(forResource: "ios_v1", withExtension: "json") else {
            fatalError("ios_v1.json is missing from the app bundle. Check the sources list in ios/project.yml.")
        }
        Hotwire.loadPathConfiguration(from: [
            .file(bundledPathConfiguration),
            .server(AppConfig.remotePathConfigurationURL)
        ])

        // Prefixes the web view's User-Agent. Hotwire Native appends
        // "Hotwire Native iOS; Turbo Native iOS; ...", which is what the
        // server looks for to tell the app apart from a browser.
        Hotwire.config.applicationUserAgentPrefix = "Fish;"

        Hotwire.config.backButtonDisplayMode = .minimal
        Hotwire.config.showDoneButtonOnModals = true
        #if DEBUG
        Hotwire.config.debugLoggingEnabled = true
        #endif
    }
}
