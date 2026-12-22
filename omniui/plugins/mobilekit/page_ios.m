//go:build ios && cgo

#import <UIKit/UIKit.h>
#import <WebKit/WebKit.h>
#import <dispatch/dispatch.h>
#include "_cgo_export.h"

static void onMain(void (^work)(void)) {
    if (NSThread.isMainThread) work();
    else dispatch_sync(dispatch_get_main_queue(), work);
}
static UIWindow *activeWindow(void) {
    UIApplication *app = UIApplication.sharedApplication;
    for (UIScene *scene in app.connectedScenes) {
        if (![scene isKindOfClass:UIWindowScene.class] || scene.activationState == UISceneActivationStateBackground) continue;
        for (UIWindow *window in ((UIWindowScene *)scene).windows) {
            if (window.isKeyWindow) return window;
        }
    }
    return [app.delegate respondsToSelector:@selector(window)] ? app.delegate.window : nil;
}
@interface OmniMobilePage : UIView <WKNavigationDelegate>
@property(nonatomic) uintptr_t token;
@property(nonatomic,assign) WKWebView *web;
@end
@implementation OmniMobilePage
- (void)finish:(NSError *)error {
    uintptr_t handle = self.token;
    self.token = 0;
    if (handle) omniPageDidLoad(handle, (char *)error.localizedDescription.UTF8String);
}
- (void)webView:(WKWebView *)web didFinishNavigation:(WKNavigation *)nav { [self finish:nil]; }
- (void)webView:(WKWebView *)web didFailNavigation:(WKNavigation *)nav withError:(NSError *)err { [self finish:err]; }
- (void)webView:(WKWebView *)web didFailProvisionalNavigation:(WKNavigation *)nav withError:(NSError *)err { [self finish:err]; }
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)web {
    [self finish:[NSError errorWithDomain:@"WebKit" code:1 userInfo:@{NSLocalizedDescriptionKey:@"Web content process exited"}]];
}
@end

uintptr_t omniPageNew(char *markup, uintptr_t handle) {
    __block OmniMobilePage *page = nil;
    onMain(^{
        UIWindow *window = activeWindow();
        if (!window) return;
        page = [[OmniMobilePage alloc] initWithFrame:CGRectZero];
        page.hidden = YES;
        page.clipsToBounds = YES;
        page.token = handle;
        WKWebViewConfiguration *config = [[WKWebViewConfiguration alloc] init];
        config.websiteDataStore = WKWebsiteDataStore.nonPersistentDataStore;
        WKWebView *web = [[WKWebView alloc] initWithFrame:CGRectZero configuration:config];
        [config release];
        web.scrollView.contentInsetAdjustmentBehavior = UIScrollViewContentInsetAdjustmentNever;
        page.web = web;
        web.navigationDelegate = page;
        [page addSubview:web];
        [window addSubview:page];
        [web loadHTMLString:[NSString stringWithUTF8String:markup] baseURL:nil];
        [web release];
    });
    return (uintptr_t)page;
}
void omniPagePlace(uintptr_t handle,double x,double y,double w,double h,double cx,double cy,double cw,double ch,int show) {
    onMain(^{
        OmniMobilePage *page = (OmniMobilePage *)handle;
        if (!show) {
            if (!page.hidden) [page endEditing:YES];
            page.hidden = YES;
            return;
        }
        UIEdgeInsets safe = page.window.safeAreaInsets;
        CGRect frame = CGRectMake(cx+safe.left,cy+safe.top,cw,ch);
        CGRect content = CGRectMake(x-cx,y-cy,w,h);
        if (!CGRectEqualToRect(page.frame,frame)) page.frame = frame;
        if (!CGRectEqualToRect(page.web.frame,content)) page.web.frame = content;
        page.hidden = NO;
    });
}
void omniPageFocus(uintptr_t handle) {
    onMain(^{ OmniMobilePage *page = (OmniMobilePage *)handle; if (!page.hidden) [page.web becomeFirstResponder]; });
}
void omniPageClose(uintptr_t handle) {
    onMain(^{
        OmniMobilePage *page = (OmniMobilePage *)handle;
        page.token = 0;
        page.web.navigationDelegate = nil;
        [page.web stopLoading];
        [page removeFromSuperview];
        [page release];
    });
}
void omniSelectionFeedback(void) {
    onMain(^{
        UISelectionFeedbackGenerator *feedback = [[UISelectionFeedbackGenerator alloc] init];
        [feedback selectionChanged];
        [feedback release];
    });
}
void omniCopyText(char *text) {
    onMain(^{ UIPasteboard.generalPasteboard.string = [NSString stringWithUTF8String:text]; });
}

int omniPower(void) {
    __block int result;
    onMain(^{
        UIDevice *device = UIDevice.currentDevice;
        BOOL prior = device.batteryMonitoringEnabled;
        if (!prior) device.batteryMonitoringEnabled = YES;
        float level = device.batteryLevel;
        int percent = level < 0 ? 0 : (int)(level * 100 + 0.5) + 1;
        result = percent | (device.batteryState == UIDeviceBatteryStateCharging ? 256 : 0)
            | (NSProcessInfo.processInfo.lowPowerModeEnabled ? 512 : 0);
        if (!prior) device.batteryMonitoringEnabled = NO;
    });
    return result;
}
void omniKeepScreenOn(int enabled) {
    onMain(^{ UIApplication.sharedApplication.idleTimerDisabled = enabled != 0; });
}
int omniShareText(char *text) {
    __block int shown = 0;
    onMain(^{
        UIViewController *parent = activeWindow().rootViewController;
        if (!parent || parent.presentedViewController || !parent.view.window) return;
        NSString *value = [NSString stringWithUTF8String:text];
        UIActivityViewController *sheet = [[UIActivityViewController alloc] initWithActivityItems:@[value] applicationActivities:nil];
        UIPopoverPresentationController *popover = sheet.popoverPresentationController;
        if (popover) {
            popover.sourceView = parent.view;
            popover.sourceRect = CGRectMake(CGRectGetMidX(parent.view.bounds), CGRectGetMidY(parent.view.bounds), 1, 1);
            popover.permittedArrowDirections = 0;
        }
        [parent presentViewController:sheet animated:YES completion:nil];
        [sheet release];
        shown = 1;
    });
    return shown;
}
