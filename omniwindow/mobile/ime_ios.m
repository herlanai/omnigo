//go:build ios && cgo

#import <UIKit/UIKit.h>
#import <dispatch/dispatch.h>
#include "_cgo_export.h"

static void uiSync(void (^fn)(void)) {
    if (NSThread.isMainThread) fn();
    else dispatch_sync(dispatch_get_main_queue(), fn);
}

@interface OmniKeyboard : UITextView <UITextViewDelegate>
@property(nonatomic) uintptr_t token;
@property(nonatomic) BOOL multiline;
@property(nonatomic) BOOL queued;
@end

@implementation OmniKeyboard
- (void)changed {
    if (self.queued || !self.token) return;
    self.queued = YES;
    // UIKit updates selection and markedTextRange in separate delegate calls.
    dispatch_async(dispatch_get_main_queue(), ^{
        self.queued = NO;
        if (!self.token) return;
        NSRange selection = self.selectedRange;
        if (selection.location == NSNotFound) return;
        UITextRange *range = self.markedTextRange;
        NSInteger start = -1, length = 0;
        if (range && !range.empty) {
            start = [self offsetFromPosition:self.beginningOfDocument toPosition:range.start];
            length = [self offsetFromPosition:range.start toPosition:range.end];
        }
        NSString *text = self.text ?: @"";
        omniKeyboardEvent(self.token, (char *)text.UTF8String, (int)[text lengthOfBytesUsingEncoding:NSUTF8StringEncoding],
            (int)selection.location, (int)selection.length, (int)start, (int)length);
    });
}
- (void)textViewDidChange:(UITextView *)view { [self changed]; }
- (void)textViewDidChangeSelection:(UITextView *)view { [self changed]; }
- (void)unmarkText { [super unmarkText]; [self changed]; }
- (BOOL)textView:(UITextView *)view shouldChangeTextInRange:(NSRange)range replacementText:(NSString *)text {
    if (!self.multiline && [text isEqualToString:@"\n"]) {
        [self resignFirstResponder];
        return NO;
    }
    return YES;
}
@end

uintptr_t omniKeyboardShow(uintptr_t token, char *text, int bytes, int start, int length, int multiline, int secure) {
    __block OmniKeyboard *editor = nil;
    uiSync(^{
        UIWindow *window = nil;
        for (UIScene *scene in UIApplication.sharedApplication.connectedScenes) {
            if (![scene isKindOfClass:UIWindowScene.class] || scene.activationState == UISceneActivationStateBackground) continue;
            for (UIWindow *w in ((UIWindowScene *)scene).windows) if (w.isKeyWindow) {window = w; break;}
            if (window) break;
        }
        if (!window && [UIApplication.sharedApplication.delegate respondsToSelector:@selector(window)])
            window = UIApplication.sharedApplication.delegate.window;
        if (!window) return;
        editor = [[OmniKeyboard alloc] initWithFrame:CGRectMake(0, 0, 1, 1)];
        editor.alpha = 0.01;
        editor.accessibilityElementsHidden = YES;
        editor.multiline = multiline;
        editor.secureTextEntry = secure;
        if (secure) {
            editor.autocorrectionType = UITextAutocorrectionTypeNo;
            editor.spellCheckingType = UITextSpellCheckingTypeNo;
        }
        editor.returnKeyType = multiline ? UIReturnKeyDefault : UIReturnKeyDone;
        NSString *initial = [[NSString alloc] initWithBytes:text length:bytes encoding:NSUTF8StringEncoding];
        editor.text = initial;
        [initial release];
        editor.selectedRange = NSMakeRange(start, length);
        [window addSubview:editor];
        if (![editor becomeFirstResponder]) {
            [editor removeFromSuperview];
            [editor release];
            editor = nil;
            return;
        }
        editor.token = token;
        editor.delegate = editor;
    });
    return (uintptr_t)editor;
}

void omniKeyboardHide(uintptr_t value) {
    uiSync(^{
        OmniKeyboard *editor = (OmniKeyboard *)value;
        editor.token = 0;
        editor.delegate = nil;
        [editor resignFirstResponder];
        [editor removeFromSuperview];
        [editor release];
    });
}
