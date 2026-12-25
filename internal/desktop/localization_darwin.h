#import <Cocoa/Cocoa.h>

NSString *LFText(NSString *source);
void LFLocalizeView(NSView *view);
void LFRememberLabel(NSTextField *label,NSString *source);
void LFRelocalizeControls(NSView *view,NSDictionary *previous);
