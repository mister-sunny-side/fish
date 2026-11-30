import HotwireNative
import UIKit

final class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?

    /// A native tab bar. Each tab gets its own navigator: a navigation stack
    /// whose screens are web views showing pages from the Fish server.
    /// Tabs other than the first load when they are first selected.
    private let tabBarController = HotwireTabBarController(lazyLoadTabs: true)

    func scene(
        _ scene: UIScene,
        willConnectTo session: UISceneSession,
        options connectionOptions: UIScene.ConnectionOptions
    ) {
        guard let windowScene = scene as? UIWindowScene else { return }

        let window = UIWindow(windowScene: windowScene)
        window.rootViewController = tabBarController
        window.makeKeyAndVisible()
        self.window = window

        tabBarController.load(HotwireTab.all)
    }
}
