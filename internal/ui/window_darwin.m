#import <Cocoa/Cocoa.h>
#include <stdatomic.h>
#include <string.h>

#include "_cgo_export.h"
#include "window_darwin.h"

@interface MatoCareDelegate : NSObject <NSApplicationDelegate>
@end

@implementation MatoCareDelegate {
    BOOL _linkCame;
}

// The handler must exist before the launch is complete: macOS sends the link that started the
// program at that moment.
- (void)applicationWillFinishLaunching:(NSNotification *)notification {
    [[NSAppleEventManager sharedAppleEventManager] setEventHandler:self
                                                       andSelector:@selector(openLink:withReply:)
                                                     forEventClass:kInternetEventClass
                                                        andEventID:kAEGetURL];
}

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    // The link can come a moment after the start. Without one, a person opened the app.
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 2 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
        if (!self->_linkCame) {
            matocareOpenedByHand([self isInApplications] ? 1 : 0);
        }
    });
}

// macOS can run an app that was just downloaded from a random read-only place. That place, like
// the downloads, is not one of these two.
- (BOOL)isInApplications {
    NSString *place = [[[NSBundle mainBundle] bundlePath] stringByResolvingSymlinksInPath];
    NSString *own = [NSHomeDirectory() stringByAppendingPathComponent:@"Applications"];
    return [place hasPrefix:@"/Applications/"] || [place hasPrefix:[own stringByAppendingString:@"/"]];
}

- (void)openLink:(NSAppleEventDescriptor *)event withReply:(NSAppleEventDescriptor *)reply {
    NSString *link = [[event paramDescriptorForKeyword:keyDirectObject] stringValue];
    if (link != nil) {
        _linkCame = YES;
        matocareOpenLink((char *)[link UTF8String]);
    }
}

@end

void matocareRunLoop(void) {
    @autoreleasepool {
        static MatoCareDelegate *delegate; // NSApp does not keep it
        delegate = [[MatoCareDelegate alloc] init];
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        [NSApp setDelegate:delegate];
        [NSApp run];
    }
}

void matocareQuitWhenIdle(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        // A new link can have come between the end of the last read and now.
        if (!matocareBusy()) {
            [NSApp terminate:nil];
        }
    });
}

// One window at a time: a new read starts after the old one has ended.
static atomic_bool cancelled;

void matocareAlertReset(void) { atomic_store(&cancelled, false); }
void matocareAlertCancel(void) { atomic_store(&cancelled, true); }

// Shows a window and returns 1 only for a click on the first button. Call it outside the main thread.
int matocareAlert(const char *text, const char *first, const char *second) {
    NSString *message = [NSString stringWithUTF8String:text];
    NSString *firstTitle = [NSString stringWithUTF8String:first];
    NSString *secondTitle = [NSString stringWithUTF8String:second];
    if (message == nil || firstTitle == nil || secondTitle == nil) {
        return 0;
    }
    __block NSModalResponse answer = NSModalResponseAbort;
    dispatch_sync(dispatch_get_main_queue(), ^{
        @autoreleasepool {
            NSAlert *alert = [[NSAlert alloc] init];
            alert.messageText = message;
            NSButton *yes = [alert addButtonWithTitle:firstTitle];
            if (secondTitle.length > 0) {
                // The Enter key is a no.
                NSButton *no = [alert addButtonWithTitle:secondTitle];
                yes.keyEquivalent = @"";
                no.keyEquivalent = @"\r";
            }
            NSTimer *look = [NSTimer timerWithTimeInterval:0.2 repeats:YES block:^(NSTimer *timer) {
                if (!atomic_load(&cancelled)) {
                    return;
                }
                [timer invalidate];
                [NSApp stopModalWithCode:NSModalResponseAbort];
                // The window sees the stop only at its next event, so send one.
                NSEvent *wake = [NSEvent otherEventWithType:NSEventTypeApplicationDefined
                                                   location:NSZeroPoint
                                              modifierFlags:0
                                                  timestamp:0
                                               windowNumber:0
                                                    context:nil
                                                    subtype:0
                                                      data1:0
                                                      data2:0];
                [NSApp postEvent:wake atStart:YES];
            }];
            [[NSRunLoop currentRunLoop] addTimer:look forMode:NSModalPanelRunLoopMode];
            [NSApp activateIgnoringOtherApps:YES];
            alert.window.level = NSFloatingWindowLevel;
            answer = [alert runModal];
            [look invalidate];
        }
    });
    return answer == NSAlertFirstButtonReturn ? 1 : 0;
}

// The caller frees the text.
char *matocareLocale(void) {
    @autoreleasepool {
        NSString *language = [[NSLocale preferredLanguages] firstObject];
        return strdup(language == nil ? "" : [language UTF8String]);
    }
}
