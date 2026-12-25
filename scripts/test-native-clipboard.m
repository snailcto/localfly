#import <Cocoa/Cocoa.h>
#import "../internal/desktop/quick_darwin.m"
#import "../internal/desktop/hotkey_darwin.m"
#import "../internal/desktop/native_darwin.m"

void goNativeAction(char *action,char *payload) {}
#define CHECK(condition) do { if (!(condition)) { fprintf(stderr,"Failed at line %d: %s",__LINE__,#condition); fputc(10,stderr); exit(1); } } while (0)

// Private pasteboard, hidden windows, and simulated transport only.
@interface LFTestQuick : LFQuickController
@property(strong) NSPasteboard *testClipboard;
@property NSUInteger previews;
@end
@implementation LFTestQuick
- (NSPasteboard *)clipboard { return self.testClipboard; }
- (void)showPanel {
    if(self.silentStaging)return;
    [self buildPanel];[self refreshTargets];[self updateSendButton];self.previews++;
}
@end
@interface LFTestDrag : NSObject
@property(strong) NSPasteboard *draggingPasteboard;
@end
@implementation LFTestDrag
@end

static NSDictionary *State(BOOL enabled, BOOL online) {
    return @{@"peerId":online?@"peer-a":@"", @"target":online?@"Test Mac":@"尚未连接设备",
             @"targets":online?@[@{@"id":@"peer-a",@"name":@"Test Mac"}]:@[], @"clipboardPrompt":@(enabled)};
}
static void CopyText(NSPasteboard *board, NSString *text) {
    [board clearContents];[board setString:text forType:NSPasteboardTypeString];
}
static void HotkeyEvent(LFHotkeyController *controller, UInt32 identifier) {
    EventRef event=NULL;
    CHECK(CreateEvent(NULL,kEventClassKeyboard,kEventHotKeyPressed,0,kEventAttributeNone,&event)==noErr);
    EventHotKeyID key={0x4C466C79,identifier};
    CHECK(SetEventParameter(event,kEventParamDirectObject,typeEventHotKeyID,sizeof(key),&key)==noErr);
    LFHotkeyPressed(NULL,event,(__bridge void *)controller);ReleaseEvent(event);
}

int main(void) { @autoreleasepool {
    [NSApplication sharedApplication];
    LFTestQuick *quick=[[LFTestQuick alloc]initWithAnchor:nil];
    quick.testClipboard=[NSPasteboard pasteboardWithUniqueName];
    __block NSUInteger submitted=0,changes=0;
    __block NSDictionary *payload=nil;
    __block NSString *label=@"";
    quick.submit=^(NSString *json){submitted++;payload=[NSJSONSerialization JSONObjectWithData:[json dataUsingEncoding:NSUTF8StringEncoding] options:0 error:nil];};
    quick.ballChanged=^(NSString *text,NSString *detail,BOOL ready){changes++;label=text;CHECK(text.length==0||text.length==2);};
    [quick applyState:State(YES,YES)];
    CopyText(quick.testClipboard,@"独立剪贴板测试");
    [quick applyState:State(YES,YES)];CHECK(changes==0);CHECK(submitted==0);
    [quick setAssistantHovered:YES];CHECK([label isEqual:@"发送"]);CHECK(quick.hoverReady);CHECK(submitted==0);
    CHECK(quick.panel==nil);
    [quick setAssistantHovered:NO];CHECK(label.length==0);CHECK(!quick.hoverReady);
    [quick sendHoveredClipboard];CHECK(submitted==0);
    [quick setAssistantHovered:YES];[quick activateBall];
    CHECK(submitted==1);CHECK([payload[@"text"]isEqual:@"独立剪贴板测试"]);
    CHECK([payload[@"peerId"]isEqual:@"peer-a"]);CHECK(quick.previews==0);CHECK([label isEqual:@"传送"]);
    NSString *firstID=payload[@"requestId"];
    [quick sendClipboardDirect];[quick sendHoveredClipboard];CHECK(submitted==1);
    [quick completeRequest:firstID error:@"模拟网络失败"];
    CHECK(!quick.sending);CHECK([label isEqual:@"重试"]);CHECK(quick.previews==0);
    [quick activateBall];CHECK(submitted==2);CHECK([payload[@"requestId"]isEqual:firstID]);
    [quick completeRequest:firstID error:@""];CHECK(quick.completed);CHECK([label isEqual:@"完成"]);[quick cancel];
    [quick applyState:State(YES,NO)];[quick dismissClipboardPrompt];[quick setAssistantHovered:YES];
    CHECK([label isEqual:@"未连"]);CHECK(!quick.hoverReady);
    [quick sendClipboardDirect];CHECK(submitted==2);CHECK(quick.previews==0);
    [quick applyState:State(YES,YES)];
    [quick stagePasteboard:quick.testClipboard];[quick cancel];CHECK(submitted==2);
    NSUInteger previews=quick.previews;
    [quick applyState:State(NO,YES)];[quick dismissClipboardPrompt];
    CopyText(quick.testClipboard,@"关闭悬停");[quick setAssistantHovered:YES];CHECK(label.length==0);
    [quick sendClipboardDirect];CHECK(submitted==3);
    [quick completeRequest:payload[@"requestId"] error:@""];[quick cancel];
    [quick.testClipboard setData:[NSData data] forType:@"org.nspasteboard.ConcealedType"];
    [quick sendClipboardDirect];CHECK(submitted==3);
    NSBitmapImageRep *bitmap=[[NSBitmapImageRep alloc]initWithBitmapDataPlanes:NULL pixelsWide:2 pixelsHigh:2 bitsPerSample:8 samplesPerPixel:4 hasAlpha:YES isPlanar:NO colorSpaceName:NSCalibratedRGBColorSpace bytesPerRow:0 bitsPerPixel:0];
    NSData *png=[bitmap representationUsingType:NSBitmapImageFileTypePNG properties:@{}];CHECK(png.length>0);
    [quick.testClipboard clearContents];[quick.testClipboard setData:png forType:NSPasteboardTypePNG];
    CHECK([quick sendPasteboardDirect:quick.testClipboard]);CHECK(submitted==4);CHECK([payload[@"kind"]isEqual:@"image"]);
    CHECK([[[NSData alloc]initWithBase64EncodedString:payload[@"image"] options:0]isEqual:png]);
    [quick completeRequest:payload[@"requestId"] error:@""];[quick cancel];
    [quick.testClipboard clearContents];
    NSURL *file=[NSURL fileURLWithPath:@"/System/Library/CoreServices/SystemVersion.plist"];
    [quick.testClipboard writeObjects:@[file]];
    CHECK([quick sendPasteboardDirect:quick.testClipboard]);CHECK(submitted==5);CHECK([payload[@"paths"]isEqual:@[file.path]]);
    [quick completeRequest:payload[@"requestId"] error:@""];[quick cancel];
    CopyText(quick.testClipboard,@"   ");[quick sendClipboardDirect];CHECK(submitted==5);CHECK(quick.previews==previews);
    [quick cancel];[quick applyState:State(YES,YES)];[quick dismissClipboardPrompt];
    CopyText(quick.testClipboard,@"旧内容");[quick setAssistantHovered:YES];
    CopyText(quick.testClipboard,@"新内容");[quick sendHoveredClipboard];CHECK(submitted==5);
    [quick sendHoveredClipboard];CHECK(submitted==6);CHECK([payload[@"text"]isEqual:@"新内容"]);
    [quick completeRequest:payload[@"requestId"] error:@""];[quick cancel];
    [quick dismissClipboardPrompt];[quick setAssistantHovered:YES];
    NSDictionary *other=@{@"peerId":@"peer-b",@"target":@"Other",@"targets":@[@{@"id":@"peer-b",@"name":@"Other"}],@"clipboardPrompt":@YES};
    [quick applyState:other];CHECK(!quick.hoverReady);[quick sendHoveredClipboard];CHECK(submitted==6);
    [quick applyState:State(YES,YES)];[quick dismissClipboardPrompt];
    delegate=[LFDelegate new];delegate.quick=quick;delegate.hotkeys=[LFHotkeyController new];
    LFDropView *view=[[LFDropView alloc]initWithFrame:NSMakeRect(0,0,104,104)];
    NSPanel *window=[[NSPanel alloc]initWithContentRect:view.bounds styleMask:NSWindowStyleMaskBorderless backing:NSBackingStoreBuffered defer:NO];
    window.contentView=view;delegate.drop=view;delegate.panel=window;
    quick.ballChanged=^(NSString *text,NSString *detail,BOOL ready){view.clipboardLabel=text;[view refreshAppearance];};
    NSRect edgeScreen=NSScreen.mainScreen.visibleFrame;
    CHECK([LFSnapEdgeForPoint(NSMakePoint(NSMinX(edgeScreen)+2,NSMidY(edgeScreen)),edgeScreen,28)isEqual:@"left"]);
    CHECK([LFSnapEdgeForPoint(NSMakePoint(NSMaxX(edgeScreen)-2,NSMidY(edgeScreen)),edgeScreen,28)isEqual:@"right"]);
    CHECK([LFSnapEdgeForPoint(NSMakePoint(NSMidX(edgeScreen),NSMinY(edgeScreen)+2),edgeScreen,28)isEqual:@"bottom"]);
    CHECK([LFSnapEdgeForPoint(NSMakePoint(NSMidX(edgeScreen),NSMaxY(edgeScreen)-2),edgeScreen,28)isEqual:@"top"]);
    CHECK(LFSnapEdgeForPoint(NSMakePoint(NSMidX(edgeScreen),NSMidY(edgeScreen)),edgeScreen,28)==nil);
    for(NSScreen *screen in NSScreen.screens){
        NSRect area=screen.visibleFrame;
        // A stale saved display must not override the display where a drag ends.
        view.edgeScreenID=@(-1);
        NSPoint dropPoint=NSMakePoint(NSMaxX(area)-1,NSMidY(area));
        CHECK([view screenNearestPoint:dropPoint]==screen);
        [view finishDragAtScreenPoint:dropPoint];
        CHECK([view.edge isEqual:@"right"]);
        CHECK([view.edgeScreenID isEqual:LFScreenID(screen)]);
        [view finishDragAtScreenPoint:NSMakePoint(NSMidX(area),NSMidY(area))];
        CHECK(view.edge.length==0);CHECK(view.edgeScreenID==nil);
    }
    for(NSString *edge in @[@"left",@"right",@"bottom",@"top"]){
        [view snapToScreenEdge:edge screenFrame:edgeScreen];
        NSRect f=window.frame;
        CGFloat exposure=0;
        if([edge isEqual:@"left"])exposure=NSMaxX(NSMakeRect(f.origin.x+19,0,66,66))-NSMinX(edgeScreen);
        if([edge isEqual:@"right"])exposure=NSMaxX(edgeScreen)-NSMinX(NSMakeRect(f.origin.x+19,0,66,66));
        if([edge isEqual:@"bottom"])exposure=NSMaxY(NSMakeRect(0,f.origin.y+19,66,66))-NSMinY(edgeScreen);
        if([edge isEqual:@"top"])exposure=NSMaxY(edgeScreen)-NSMinY(NSMakeRect(0,f.origin.y+19,66,66));
        CHECK(fabs(exposure-17)<0.1);
        [view restoreEdge:edge onScreen:NSScreen.mainScreen];
        CHECK([view.edge isEqual:edge]);
        [view revealFromScreenEdge];CHECK(view.edge.length==0);
    }
    [view snapToScreenEdge:@"right" screenFrame:edgeScreen];
    NSRect hiddenFrame=window.frame;
    CHECK(fabs(NSMaxX(edgeScreen)-(hiddenFrame.origin.x+19)-17)<0.1);
    NSEvent *entry=[NSEvent enterExitEventWithType:NSEventTypeMouseEntered location:NSMakePoint(52,52) modifierFlags:0 timestamp:0 windowNumber:window.windowNumber context:nil eventNumber:1 trackingNumber:1 userData:NULL];
    [view mouseEntered:entry];CHECK([view.clipboardLabel isEqual:@"发送"]);CHECK(window.frame.size.width==104);
    CHECK(view.edge.length==0);
    NSRect revealed=window.frame;
    CHECK(fabs(NSMaxX(edgeScreen)-NSMaxX(NSMakeRect(revealed.origin.x+19,revealed.origin.y+19,66,66)))<0.1);
    [view collapseIfNeeded];CHECK([view.edge isEqual:@"right"]);CHECK(fabs(NSMaxX(edgeScreen)-(window.frame.origin.x+19)-17)<0.1);
    [view mouseEntered:entry];view.returnEdge=nil;view.returnScreenID=nil;
    CopyText(quick.testClipboard,@"双击不得发送");
    NSUInteger beforeDoubleClick=submitted;
    [view handleClickCount:1];[view handleClickCount:2];
    [[NSRunLoop currentRunLoop]runUntilDate:[NSDate dateWithTimeIntervalSinceNow:NSEvent.doubleClickInterval+0.1]];
    CHECK(submitted==beforeDoubleClick);
    [view finishDragAtScreenPoint:NSMakePoint(NSMaxX(edgeScreen)-1,NSMidY(edgeScreen))];
    CHECK([view.edge isEqual:@"right"]);
    CHECK(!window.visible);[view mouseExited:entry];CHECK(view.clipboardLabel.length==0);
    [quick.testClipboard clearContents];[quick.testClipboard writeObjects:@[file]];
    LFTestDrag *drag=[LFTestDrag new];drag.draggingPasteboard=quick.testClipboard;
    [view snapToScreenEdge:@"left" screenFrame:edgeScreen];
    [view draggingEntered:(id<NSDraggingInfo>)drag];CHECK(window.frame.size.width==104);CHECK(view.edge.length==0);
    CHECK([view performDragOperation:(id<NSDraggingInfo>)drag]);CHECK(submitted==7);CHECK(quick.previews==previews);
    [view collapseIfNeeded];CHECK([view.edge isEqual:@"left"]);
    NSString *dropID=payload[@"requestId"];
    [quick completeRequest:dropID error:@"模拟拖入失败"];CopyText(quick.testClipboard,@"不应替换重试内容");
    [quick activateBall];CHECK(submitted==8);CHECK([payload[@"requestId"]isEqual:dropID]);CHECK([payload[@"paths"]isEqual:@[file.path]]);
    [quick completeRequest:payload[@"requestId"] error:@""];[quick cancel];[quick dismissClipboardPrompt];
    [quick.testClipboard clearContents];[quick.testClipboard setData:png forType:NSPasteboardTypePNG];
    CHECK([view performDragOperation:(id<NSDraggingInfo>)drag]);CHECK(submitted==9);CHECK([payload[@"kind"]isEqual:@"image"]);CHECK(quick.previews==previews);
    [quick completeRequest:payload[@"requestId"] error:@""];[quick cancel];[quick dismissClipboardPrompt];
    // Language changes affect labels and menus, preserving editable content and names.
    NSTextField *uiLabel=LFLabel(@"发送至",NSMakeRect(0,0,80,20),12,NSColor.labelColor);
    NSTextField *userText=[NSTextField textFieldWithString:@"发送至"];
    NSView *surface=[NSView new];[surface addSubview:uiLabel];[surface addSubview:userText];
    NSDictionary *english=@{@"发送至":@"Send to",@"发送":@"Send",@"显示悬浮助手":@"Show assistant"};
    lfSetLocale(jsonString(english).UTF8String);
    LFRelocalizeControls(surface,@{});
    CHECK([uiLabel.stringValue isEqual:@"Send to"]);CHECK([userText.stringValue isEqual:@"发送至"]);
    CHECK([view.target isEqual:@"尚未连接设备"]);CHECK([LFText(@"发送")isEqual:@"Send"]);
    lfSetLocale("{}");LFRelocalizeControls(surface,english);
    CHECK([uiLabel.stringValue isEqual:@"发送至"]);
    // Hide while a click is pending must cancel that send and restore edge state.
    [quick setAssistantHovered:YES];NSUInteger beforeHide=submitted;
    [view handleClickCount:1];[delegate setAssistantVisible:YES];CHECK(window.visible);
    [delegate setAssistantVisible:NO];CHECK(!window.visible);CHECK(!quick.hoverReady);
    [[NSRunLoop currentRunLoop]runUntilDate:[NSDate dateWithTimeIntervalSinceNow:NSEvent.doubleClickInterval+0.1]];
    CHECK(submitted==beforeHide);
    [delegate setAssistantVisible:YES];CHECK(window.visible);[delegate setAssistantVisible:NO];
    puts("PASS: native language changes preserve content; assistant switch shows/hides and cancels pending click");
    puts("PASS: simple orb, clipboard send, edge hide/reveal, file drop reveal, retry and deduplication");
    LFHotkeyController *first=[LFHotkeyController new],*second=[LFHotkeyController new];
    __block NSString *firstError=nil,*secondError=nil,*returnError=nil;
    __block NSUInteger returned=0;
    first.statusChanged=^(NSString *error){firstError=error;};second.statusChanged=^(NSString *error){secondError=error;};
    first.returnPressed=^{returned++;};first.returnStatusChanged=^(NSString *error){returnError=error;};
    NSDictionary *defaultKey=@{@"key":@"9",@"modifiers":@15};
    [first applyShortcut:defaultKey];CHECK(firstError!=nil);CHECK(firstError.length==0);
    [second applyShortcut:defaultKey];CHECK(secondError.length>0);
    first.returnEnabled=YES;CHECK(returnError!=nil);CHECK(returnError.length==0);CHECK(first.returnKey!=NULL);CHECK(first.enterKey!=NULL);
    HotkeyEvent(first,2);CHECK(returned==1);HotkeyEvent(first,3);CHECK(returned==2);
    first.returnEnabled=NO;CHECK(first.returnKey==NULL);CHECK(first.enterKey==NULL);HotkeyEvent(first,2);CHECK(returned==2);
    first.returnEnabled=YES;first.capturing=YES;CHECK(!first.returnEnabled);CHECK(first.returnKey==NULL);
    [second applyShortcut:@{@"key":@"8",@"modifiers":@15}];CHECK(secondError.length==0);
    [second applyShortcut:defaultKey];CHECK(secondError.length==0);
    [second stop];first.capturing=NO;CHECK(firstError.length==0);
    CopyText(quick.testClipboard,@"回车发送");[quick setAssistantHovered:YES];
    first.returnPressed=^{[quick sendHoveredClipboard];};
    quick.ballChanged=^(NSString *text,NSString *detail,BOOL ready){if(!ready)first.returnEnabled=NO;};
    first.returnEnabled=YES;HotkeyEvent(first,2);CHECK(submitted==10);CHECK([payload[@"text"]isEqual:@"回车发送"]);CHECK(!first.returnEnabled);
    HotkeyEvent(first,2);CHECK(submitted==10);
    [quick completeRequest:payload[@"requestId"] error:@""];[quick cancel];[quick dismissClipboardPrompt];
    [first stop];[quick.testClipboard releaseGlobally];
    puts("PASS: custom shortcut, conflicts, temporary Return and keypad Enter registration, dispatch, release on leave/capture/stop");
} return 0; }
