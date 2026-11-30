import HotwireNative
import UIKit

/// The app's tabs. They mirror the "Top" and "New" links in the web header,
/// which the server leaves out of pages it renders for the app.
extension HotwireTab {
    static let all: [HotwireTab] = [.top, .newest]

    static let top = HotwireTab(
        title: "Top",
        image: UIImage(systemName: "flame"),
        url: AppConfig.baseURL
    )

    static let newest = HotwireTab(
        title: "New",
        image: UIImage(systemName: "clock"),
        url: AppConfig.baseURL.appendingPathComponent("newest")
    )
}
