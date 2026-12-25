#import <Cocoa/Cocoa.h>
@interface LFHotkeyController : NSObject
@property(copy) void (^pressed)(void);
@property(copy) void (^returnPressed)(void);
@property(copy) void (^returnStatusChanged)(NSString *error);
@property(copy) void (^statusChanged)(NSString *error);
@property(nonatomic) BOOL capturing;
@property(nonatomic) BOOL returnEnabled;
- (void)applyShortcut:(NSDictionary *)shortcut;
- (void)stop;
@end
