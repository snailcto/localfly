#import <Cocoa/Cocoa.h>

@interface LFQuickController : NSObject
@property(copy) void (^openMain)(void);
@property(copy) void (^submit)(NSString *payload);
@property(copy) void (^ballChanged)(NSString *label, NSString *detail, BOOL ready);
- (instancetype)initWithAnchor:(NSPanel *)anchor;
- (void)showClipboard;
- (BOOL)stagePasteboard:(NSPasteboard *)pasteboard;
- (void)applyState:(NSDictionary *)state;
- (void)completeRequest:(NSString *)requestID error:(NSString *)error;
- (void)markQueued:(NSString *)requestID;
- (void)cancel;
- (void)sendClipboardDirect;
- (void)setAssistantHovered:(BOOL)hovered;
- (void)sendHoveredClipboard;
- (void)activateBall;
- (BOOL)sendPasteboardDirect:(NSPasteboard *)pasteboard;
- (void)dismissClipboardPrompt;
- (void)refreshLocalization:(NSDictionary *)previous;
@end
