//go:build darwin && desktop

#import <Foundation/Foundation.h>
#import <UserNotifications/UserNotifications.h>
#import <os/log.h>
#include "_cgo_export.h"

static BOOL obitHasBundle(void) {
    NSBundle *bundle = [NSBundle mainBundle];
    return bundle != nil && bundle.bundleIdentifier.length > 0;
}

@interface ObitNotificationDelegate : NSObject <UNUserNotificationCenterDelegate>
@end

@implementation ObitNotificationDelegate

- (void)userNotificationCenter:(UNUserNotificationCenter *)center
       willPresentNotification:(UNNotification *)notification
         withCompletionHandler:(void (^)(UNNotificationPresentationOptions options))completionHandler {
    (void)center;
    (void)notification;
    if (@available(macOS 11.0, *)) {
        completionHandler(UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionList);
        return;
    }
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
    completionHandler(UNNotificationPresentationOptionAlert);
#pragma clang diagnostic pop
}

- (void)userNotificationCenter:(UNUserNotificationCenter *)center
didReceiveNotificationResponse:(UNNotificationResponse *)response
         withCompletionHandler:(void (^)(void))completionHandler {
    (void)center;
    id raw = response.notification.request.content.userInfo[@"page"];
    if ([raw isKindOfClass:[NSString class]]) {
        const char *utf8 = [(NSString *)raw UTF8String];
        if (utf8 != NULL && utf8[0] != '\0') {
            obitHandleDarwinNotificationClick((char *)utf8);
        }
    }
    completionHandler();
}

@end

// Global strong reference prevents ARC from releasing the delegate, since
// UNUserNotificationCenter holds only a weak delegate reference.
static ObitNotificationDelegate *obitSharedDelegate = nil;

void obitEnsureNotificationDelegate(void) {
    if (!obitHasBundle()) {
        return;
    }
    if (@available(macOS 10.14, *)) {
        static dispatch_once_t onceToken;
        dispatch_once(&onceToken, ^{
            obitSharedDelegate = [ObitNotificationDelegate new];
        });
        UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
        if (center.delegate != obitSharedDelegate) {
            center.delegate = obitSharedDelegate;
        }
    }
}

static void obitDeliverRequest(UNUserNotificationCenter *center, UNNotificationRequest *request) {
    [center addNotificationRequest:request withCompletionHandler:^(NSError *err) {
        if (err) {
            os_log_error(OS_LOG_DEFAULT, "obituary notification delivery: %{public}@ %ld %{public}@", err.domain, (long)err.code, err.localizedDescription);
        }
    }];
}

void obitPostNotification(const char *title, const char *text, const char *page) {
    if (!obitHasBundle()) {
        return;
    }
    if (@available(macOS 10.14, *)) {
        obitEnsureNotificationDelegate();
        NSString *titleString = [NSString stringWithUTF8String:title ? title : ""];
        NSString *textString = [NSString stringWithUTF8String:text ? text : ""];
        UNMutableNotificationContent *content = [UNMutableNotificationContent new];
        content.title = titleString;
        content.body = textString;
        content.sound = nil;
        if (page != NULL && page[0] != '\0') {
            NSString *pageString = [NSString stringWithUTF8String:page];
            if (pageString.length > 0) {
                content.userInfo = @{@"page": pageString};
            }
        }
        UNTimeIntervalNotificationTrigger *trigger = [UNTimeIntervalNotificationTrigger triggerWithTimeInterval:0.1 repeats:NO];
        NSString *identifier = [[NSUUID UUID] UUIDString];
        UNNotificationRequest *request = [UNNotificationRequest requestWithIdentifier:identifier content:content trigger:trigger];
        UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
        [center getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *settings) {
            if (settings.authorizationStatus == UNAuthorizationStatusNotDetermined) {
                [center requestAuthorizationWithOptions:UNAuthorizationOptionAlert completionHandler:^(BOOL granted, NSError *error) {
                    if (error) {
                        os_log_error(OS_LOG_DEFAULT, "obituary notification authorization: %{public}@ %ld %{public}@", error.domain, (long)error.code, error.localizedDescription);
                    } else if (granted) {
                        obitDeliverRequest(center, request);
                    }
                }];
                return;
            }
            if (settings.authorizationStatus == UNAuthorizationStatusAuthorized ||
                settings.authorizationStatus == UNAuthorizationStatusProvisional) {
                obitDeliverRequest(center, request);
            }
        }];
    }
}
