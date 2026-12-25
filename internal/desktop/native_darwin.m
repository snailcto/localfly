#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import <QuartzCore/QuartzCore.h>
#import "quick_darwin.h"
#import "hotkey_darwin.h"
#import "localization_darwin.h"
#import <objc/runtime.h>

static NSDictionary<NSString *,NSString *> *LFTranslations;
NSString *LFText(NSString *source){if(!source)return @"";return LFTranslations[source]?:source;}
static NSString *LFSource(NSString *value,NSDictionary *catalog){
    if(catalog[value])return value;
    for(NSString *key in catalog)if([catalog[key]isEqual:value])return key;
    return value;
}
static void LFLocalizeMenu(NSMenu *menu,NSDictionary *previous){
    if(!menu)return;
    menu.title=LFText(LFSource(menu.title,previous));
    for(NSMenuItem *item in menu.itemArray){
        item.title=LFText(LFSource(item.title,previous));
        if(item.submenu)LFLocalizeMenu(item.submenu,previous);
    }
}
void LFLocalizeView(NSView *view){
    if([view isKindOfClass:NSButton.class]&&![view isKindOfClass:NSPopUpButton.class]){NSButton *button=(NSButton *)view;button.title=LFText(button.title);}
    for(NSView *child in view.subviews)LFLocalizeView(child);
}
static char LFLabelSourceKey;
void LFRememberLabel(NSTextField *label,NSString *source){
    if(source.length)objc_setAssociatedObject(label,&LFLabelSourceKey,LFSource(source,LFTranslations),OBJC_ASSOCIATION_COPY_NONATOMIC);
}
void LFRelocalizeControls(NSView *view,NSDictionary *previous){
    NSString *source=objc_getAssociatedObject(view,&LFLabelSourceKey);
    if(source&&[view isKindOfClass:NSTextField.class])[(NSTextField *)view setStringValue:LFText(source)];
    if([view isKindOfClass:NSButton.class]&&![view isKindOfClass:NSPopUpButton.class]){NSButton *button=(NSButton *)view;button.title=LFText(LFSource(button.title,previous));}
    for(NSView *child in view.subviews)LFRelocalizeControls(child,previous);
}

extern void goNativeAction(char *,char *);
static void sendAction(NSString *action, NSString *payload) { goNativeAction((char *)action.UTF8String,(char *)(payload ?: @"").UTF8String); }
static NSString *jsonString(id obj) { NSData *data=[NSJSONSerialization dataWithJSONObject:obj options:0 error:nil];return [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding] ?: @"{}"; }
static NSNumber *LFScreenID(NSScreen *screen){return screen.deviceDescription[@"NSScreenNumber"];}

@class LFDelegate;
static LFDelegate *delegate;

@interface LFDropView : NSView
@property BOOL hovering;
@property BOOL online;
@property(strong) NSString *target;
@property(strong) NSString *detail;
@property double progress;
@property(strong) NSString *clipboardLabel;
@property BOOL pointerInside;
@property(strong) NSString *edge;
@property(strong) NSNumber *edgeScreenID;
@property(strong) NSString *returnEdge;
@property(strong) NSNumber *returnScreenID;
@property(strong) NSTrackingArea *tracking;
@property(strong) CAShapeLayer *progressRing;
- (void)refreshAppearance;
- (BOOL)pointerOverBall;
- (void)snapToScreenEdge:(NSString *)edge screenFrame:(NSRect)screen;
- (void)revealFromScreenEdge;
- (void)finishDragAtScreenPoint:(NSPoint)point;
- (void)updateExpansion:(BOOL)animated;
- (void)handleClickCount:(NSInteger)clickCount;
@end

@interface LFDelegate : NSObject <NSApplicationDelegate,NSWindowDelegate,WKScriptMessageHandler,WKNavigationDelegate,WKUIDelegate>
@property(strong) NSWindow *window;
@property(strong) NSPanel *panel;
@property(strong) LFDropView *drop;
@property(strong) WKWebView *web;
@property(strong) NSStatusItem *status;
@property(strong) NSMenuItem *floatItem;
@property(strong) NSString *url;
@property(strong) NSString *host;
@property(strong) NSString *port;
@property BOOL quitting;
@property(strong) NSString *root;
@property(strong) NSMutableDictionary *settings;
@property(strong) LFQuickController *quick;
@property(strong) LFHotkeyController *hotkeys;
@property(strong) NSMenuItem *autoOpenItem;
@property BOOL autoOpenReceived;
@property(strong) NSString *pendingFocusPeer;
- (void)showMain;
- (void)toggleFloat;
- (void)setAssistantVisible:(BOOL)visible;
- (void)saveSettings;
- (void)pasteQuick;
- (void)toggleAutoOpen;
- (void)showPreferences;
- (void)focusLatest:(NSString *)peer;
- (void)applyPendingFocus;
@end

@implementation LFDropView
- (instancetype)initWithFrame:(NSRect)frame {
    if((self=[super initWithFrame:frame])){
        [self registerForDraggedTypes:@[NSPasteboardTypeFileURL,NSPasteboardTypePNG,NSPasteboardTypeTIFF,NSPasteboardTypeString]];
        self.target=LFText(@"尚未连接设备");
        self.detail=LFText(@"悬停发送剪贴板 · 双击会话");
        self.progress=-1;
        self.wantsLayer=YES;
        self.progressRing=[CAShapeLayer layer];
        self.progressRing.fillColor=NSColor.clearColor.CGColor;
        self.progressRing.lineWidth=2;
        self.progressRing.lineCap=kCALineCapRound;
        [self.layer addSublayer:self.progressRing];
        [self setAccessibilityElement:YES];
        [self setAccessibilityRole:NSAccessibilityButtonRole];
        [self setAccessibilityLabel:LFText(@"LocalFly 悬浮传送助手")];
        [self setAccessibilityHelp:LFText(@"拖入文件或图片直接发送；复制后悬停显示发送，单击或回车发送，双击打开会话，拖动调整位置。")];
    }
    return self;
}
- (BOOL)isFlipped{return YES;}
- (BOOL)acceptsFirstMouse:(NSEvent *)event{return YES;}
- (BOOL)accessibilityPerformPress{[delegate.quick activateBall];return YES;}
- (void)updateTrackingAreas {
    [super updateTrackingAreas];
    if(self.tracking)[self removeTrackingArea:self.tracking];
    self.tracking=[[NSTrackingArea alloc]initWithRect:NSMakeRect(self.bounds.size.width-85,19,66,66) options:NSTrackingMouseEnteredAndExited|NSTrackingActiveAlways owner:self userInfo:nil];
    [self addTrackingArea:self.tracking];
}
- (void)mouseEntered:(NSEvent *)event {
    self.pointerInside=YES;
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(collapseIfNeeded) object:nil];
    if(self.edge.length){self.returnEdge=self.edge;self.returnScreenID=self.edgeScreenID;}
    [self revealFromScreenEdge];
    [self updateExpansion:YES];
    if(!self.hovering)[delegate.quick setAssistantHovered:YES];
}
- (void)mouseExited:(NSEvent *)event {
    self.pointerInside=NO;
    [delegate.quick setAssistantHovered:NO];
    [self performSelector:@selector(collapseIfNeeded) withObject:nil afterDelay:0.25];
}
- (void)collapseIfNeeded{
    [self updateExpansion:YES];
    if(self.returnEdge.length){
        NSScreen *screen=nil;
        for(NSScreen *candidate in NSScreen.screens)if([LFScreenID(candidate)isEqual:self.returnScreenID]){screen=candidate;break;}
        [self snapToScreenEdge:self.returnEdge screenFrame:(screen?:NSScreen.mainScreen).visibleFrame];
        self.returnEdge=nil;self.returnScreenID=nil;[delegate saveSettings];
    }
}
- (void)activateAfterClick{[delegate.quick activateBall];}
- (void)handleClickCount:(NSInteger)clickCount{
    if(clickCount>=2){
        [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(activateAfterClick) object:nil];
        [delegate.quick dismissClipboardPrompt];[delegate showMain];
    }else{
        [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(activateAfterClick) object:nil];
        [self performSelector:@selector(activateAfterClick) withObject:nil afterDelay:NSEvent.doubleClickInterval];
    }
}
- (BOOL)pointerOverBall{
 if(!self.window.visible)return NO;
 NSPoint point=[self convertPoint:[self.window convertPointFromScreen:NSEvent.mouseLocation] fromView:nil];
 return NSPointInRect(point,NSMakeRect(self.bounds.size.width-85,19,66,66));
}
- (void)snapToScreenEdge:(NSString *)edge screenFrame:(NSRect)screen{
 if(!self.window)return;
 CGFloat visible=17,body=66,pad=19;
 NSRect frame=self.window.frame;
 if([edge isEqualToString:@"left"])frame.origin.x=NSMinX(screen)-(body-visible)-pad;
 else if([edge isEqualToString:@"right"])frame.origin.x=NSMaxX(screen)-pad-visible;
 else if([edge isEqualToString:@"bottom"])frame.origin.y=NSMinY(screen)-(body-visible)-pad;
 else if([edge isEqualToString:@"top"])frame.origin.y=NSMaxY(screen)-pad-visible;
 else return;
 for(NSScreen *candidate in NSScreen.screens)if(NSEqualRects(candidate.visibleFrame,screen)){self.edgeScreenID=LFScreenID(candidate);break;}
 self.edge=edge;
 [self.window setFrameOrigin:frame.origin];
 [self setNeedsDisplay:YES];
}
static NSString *LFSnapEdgeForPoint(NSPoint point, NSRect screen, CGFloat threshold){
 CGFloat distance[4]={fabs(point.x-NSMinX(screen)),fabs(NSMaxX(screen)-point.x),fabs(point.y-NSMinY(screen)),fabs(NSMaxY(screen)-point.y)};
 NSArray<NSString *> *edges=@[@"left",@"right",@"bottom",@"top"];
 NSUInteger best=0;for(NSUInteger i=1;i<4;i++)if(distance[i]<distance[best])best=i;
 return distance[best]<=threshold?edges[best]:nil;
}
- (NSScreen *)screenForFloatingWindow{
 if(!self.window)return NSScreen.mainScreen;
 if(self.edgeScreenID)for(NSScreen *candidate in NSScreen.screens)if([LFScreenID(candidate)isEqual:self.edgeScreenID])return candidate;
 return [self screenNearestPoint:NSMakePoint(NSMidX(self.window.frame),NSMidY(self.window.frame))];
}
- (NSScreen *)screenNearestPoint:(NSPoint)point{
 NSScreen *best=NSScreen.mainScreen;CGFloat nearest=CGFLOAT_MAX;
 for(NSScreen *candidate in NSScreen.screens){
  NSRect rect=candidate.frame;CGFloat dx=fmax(NSMinX(rect)-point.x,fmax(0,point.x-NSMaxX(rect)));
  CGFloat dy=fmax(NSMinY(rect)-point.y,fmax(0,point.y-NSMaxY(rect)));CGFloat distance=hypot(dx,dy);
  if(distance<nearest){nearest=distance;best=candidate;}
 }
 return best;
}
- (void)revealFromScreenEdge{
 if(!self.edge.length||!self.window)return;
 NSRect screen=[self screenForFloatingWindow].visibleFrame;
 NSRect frame=self.window.frame;
 if([self.edge isEqualToString:@"left"])frame.origin.x=NSMinX(screen)-19;
 else if([self.edge isEqualToString:@"right"])frame.origin.x=NSMaxX(screen)-85;
 else if([self.edge isEqualToString:@"bottom"])frame.origin.y=NSMinY(screen)-19;
 else if([self.edge isEqualToString:@"top"])frame.origin.y=NSMaxY(screen)-85;
 self.edge=@"";
 [self.window setFrameOrigin:frame.origin];
 [self setNeedsDisplay:YES];
}
- (void)finishDragAtScreenPoint:(NSPoint)point{
 NSScreen *screen=[self screenNearestPoint:point];
 NSString *edge=LFSnapEdgeForPoint(point,screen.visibleFrame,28);
 if(edge)[self snapToScreenEdge:edge screenFrame:screen.visibleFrame];
 else{self.edge=@"";self.edgeScreenID=nil;[self setNeedsDisplay:YES];}
}
- (void)restoreEdge:(NSString *)edge onScreen:(NSScreen *)screen{
 if(![edge isKindOfClass:NSString.class]||!edge.length||!screen)return;
 self.edgeScreenID=LFScreenID(screen);
 if([@[@"left",@"right",@"top",@"bottom"]containsObject:edge])[self snapToScreenEdge:edge screenFrame:screen.visibleFrame];
}
- (void)updateExpansion:(BOOL)animated {
 if(self.window&&self.window.frame.size.width!=104){
  NSRect frame=self.window.frame;frame.origin.x=NSMaxX(frame)-104;frame.size=NSMakeSize(104,104);[self.window setFrame:frame display:YES];
 }
 [self refreshAppearance];
}
- (void)layout {
    [super layout];
    [self refreshAppearance];
}
- (void)refreshAppearance {
    CGFloat x=self.bounds.size.width-88;
    [CATransaction begin];
    [CATransaction setDisableActions:YES];
    self.progressRing.frame=CGRectMake(x-5,11,82,82);
    CGPathRef circle=CGPathCreateWithEllipseInRect(CGRectMake(3,3,76,76),NULL);
    self.progressRing.path=circle;
    CGPathRelease(circle);
    self.progressRing.strokeColor=[NSColor colorWithRed:0.36 green:0.69 blue:0.51 alpha:1].CGColor;
    self.progressRing.hidden=self.progress<0&&!self.hovering;
    self.progressRing.strokeEnd=self.hovering?1:(self.progress>0?fmin(1,self.progress):0.23);
    self.progressRing.affineTransform=CGAffineTransformMakeRotation(-M_PI_2);
    [CATransaction commit];
    if(self.progress==0&&!self.hovering){
        if(![self.progressRing animationForKey:@"preparing"]){
            CABasicAnimation *spin=[CABasicAnimation animationWithKeyPath:@"transform.rotation.z"];
            spin.fromValue=@(-M_PI_2);spin.toValue=@(M_PI*1.5);spin.duration=1.8;spin.repeatCount=HUGE_VALF;
            [self.progressRing addAnimation:spin forKey:@"preparing"];
        }
    }else{[self.progressRing removeAnimationForKey:@"preparing"];}
    [self setAccessibilityValue:self.online?[NSString stringWithFormat:LFText(@"已连接 %@"),self.target]:LFText(@"尚未连接设备")];
    [self setNeedsDisplay:YES];
}
- (void)drawRect:(NSRect)dirty {
    CGFloat x=self.bounds.size.width-85;
    NSRect body=NSMakeRect(x,19,66,66);
    NSBezierPath *shell=[NSBezierPath bezierPathWithRoundedRect:body xRadius:33 yRadius:33];
    [NSGraphicsContext saveGraphicsState];
    NSShadow *shadow=[NSShadow new];shadow.shadowColor=[NSColor colorWithRed:0.10 green:0.23 blue:0.17 alpha:0.16];shadow.shadowBlurRadius=12;shadow.shadowOffset=NSMakeSize(0,-4);[shadow set];
    [[NSColor colorWithWhite:1 alpha:0.96]setFill];[shell fill];
    [NSGraphicsContext restoreGraphicsState];
    NSGradient *porcelain=[[NSGradient alloc]initWithStartingColor:[NSColor colorWithRed:0.99 green:1 blue:0.98 alpha:0.98] endingColor:[NSColor colorWithRed:0.87 green:0.92 blue:0.88 alpha:0.97]];
    [porcelain drawInBezierPath:shell angle:90];
    [[NSColor colorWithWhite:1 alpha:0.90]setStroke];shell.lineWidth=1;[shell stroke];
    NSBezierPath *rim=[NSBezierPath bezierPathWithOvalInRect:NSMakeRect(x+3,22,60,60)];
    [[NSColor colorWithRed:0.55 green:0.66 blue:0.58 alpha:0.24]setStroke];rim.lineWidth=0.65;[rim stroke];
    NSRect core=NSMakeRect(x+9,28,48,48);
    NSBezierPath *jade=[NSBezierPath bezierPathWithOvalInRect:core];
    [NSGraphicsContext saveGraphicsState];
    NSShadow *innerLift=[NSShadow new];innerLift.shadowColor=[NSColor colorWithRed:0.13 green:0.31 blue:0.23 alpha:0.25];innerLift.shadowBlurRadius=5;innerLift.shadowOffset=NSMakeSize(0,-2);[innerLift set];
    [[NSColor colorWithRed:0.24 green:0.46 blue:0.35 alpha:1]setFill];[jade fill];
    [NSGraphicsContext restoreGraphicsState];
    NSGradient *jadeGradient=[[NSGradient alloc]initWithColorsAndLocations:
        [NSColor colorWithRed:0.60 green:0.77 blue:0.65 alpha:1],0.0,
        [NSColor colorWithRed:0.31 green:0.55 blue:0.42 alpha:1],0.42,
        [NSColor colorWithRed:0.16 green:0.37 blue:0.28 alpha:1],1.0,nil];
    [jadeGradient drawInBezierPath:jade angle:90];
    [NSGraphicsContext saveGraphicsState];[jade addClip];
    NSGradient *reflection=[[NSGradient alloc]initWithStartingColor:[NSColor colorWithWhite:1 alpha:0.38] endingColor:NSColor.clearColor];
    [reflection drawInBezierPath:[NSBezierPath bezierPathWithOvalInRect:NSMakeRect(x+12,27,40,26)] angle:90];
    [NSGraphicsContext restoreGraphicsState];
    [[NSColor colorWithWhite:1 alpha:0.38]setStroke];jade.lineWidth=0.8;[jade stroke];
    if(self.clipboardLabel.length&&!self.hovering){
        NSDictionary *attributes=@{NSFontAttributeName:[NSFont systemFontOfSize:15 weight:NSFontWeightSemibold],NSForegroundColorAttributeName:[NSColor colorWithRed:0.97 green:1 blue:0.95 alpha:1]};
        NSString *label=LFText(self.clipboardLabel);
        CGFloat fontSize=15;while(fontSize>9&&[label sizeWithAttributes:attributes].width>44){fontSize-=1;attributes=@{NSFontAttributeName:[NSFont systemFontOfSize:fontSize weight:NSFontWeightSemibold],NSForegroundColorAttributeName:attributes[NSForegroundColorAttributeName]};}
        NSSize size=[label sizeWithAttributes:attributes];
        [label drawAtPoint:NSMakePoint(NSMidX(core)-size.width/2,NSMidY(core)-size.height/2) withAttributes:attributes];
    }else{
        NSImage *image=[NSImage imageWithSystemSymbolName:(self.hovering?@"arrow.down":@"paperplane.fill") accessibilityDescription:@"LocalFly"];
        image=[image imageWithSymbolConfiguration:[NSImageSymbolConfiguration configurationWithHierarchicalColor:[NSColor colorWithRed:0.97 green:1 blue:0.95 alpha:1]]];
        [image drawInRect:NSMakeRect(x+22,self.hovering?40:39,22,22)];
    }
    NSBezierPath *badge=[NSBezierPath bezierPathWithOvalInRect:NSMakeRect(x+51,69,12,12)];
    [[NSColor colorWithWhite:0.99 alpha:1]setFill];[badge fill];
    [(self.online?[NSColor colorWithRed:0.40 green:0.70 blue:0.48 alpha:1]:[NSColor colorWithRed:0.67 green:0.72 blue:0.67 alpha:1])setFill];
    [[NSBezierPath bezierPathWithOvalInRect:NSMakeRect(x+54,72,6,6)]fill];

}
- (NSDragOperation)draggingEntered:(id<NSDraggingInfo>)sender {[delegate.quick dismissClipboardPrompt];if(self.edge.length){self.returnEdge=self.edge;self.returnScreenID=self.edgeScreenID;}[NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(collapseIfNeeded) object:nil];[self revealFromScreenEdge];self.hovering=YES;[self updateExpansion:YES];return NSDragOperationCopy;}
- (NSDragOperation)draggingUpdated:(id<NSDraggingInfo>)sender{return NSDragOperationCopy;}
- (void)draggingExited:(id<NSDraggingInfo>)sender{self.hovering=NO;self.pointerInside=NO;[self updateExpansion:YES];[self performSelector:@selector(collapseIfNeeded) withObject:nil afterDelay:0.25];}
- (BOOL)prepareForDragOperation:(id<NSDraggingInfo>)sender{return YES;}
- (BOOL)performDragOperation:(id<NSDraggingInfo>)sender {
    self.hovering=NO;self.pointerInside=NSPointInRect([self convertPoint:self.window.mouseLocationOutsideOfEventStream fromView:nil],self.bounds);[self updateExpansion:YES];
    BOOL sent=[delegate.quick sendPasteboardDirect:sender.draggingPasteboard];
    if(self.returnEdge.length)[self performSelector:@selector(collapseIfNeeded) withObject:nil afterDelay:0.25];
    return sent;
}
- (void)mouseDown:(NSEvent *)event {
    delegate.hotkeys.returnEnabled=NO;
    NSPoint start=event.locationInWindow;BOOL moved=NO;
    while(YES){
        NSEvent *next=[self.window nextEventMatchingMask:NSEventMaskLeftMouseDragged|NSEventMaskLeftMouseUp];
        if(next.type==NSEventTypeLeftMouseUp)break;
        NSPoint point=NSEvent.mouseLocation;
        if(!moved){moved=YES;self.edge=@"";self.edgeScreenID=nil;self.returnEdge=nil;self.returnScreenID=nil;[delegate.quick dismissClipboardPrompt];[NSCursor.closedHandCursor push];}
        [self.window setFrameOrigin:NSMakePoint(point.x-start.x,point.y-start.y)];
    }
    if(moved){[NSCursor pop];[self finishDragAtScreenPoint:NSEvent.mouseLocation];[delegate saveSettings];}
    else [self handleClickCount:event.clickCount];
}
- (NSMenu *)menuForEvent:(NSEvent *)event{
    [delegate.quick dismissClipboardPrompt];
    NSMenu *menu=[NSMenu new];
    [menu addItemWithTitle:LFText(@"粘贴并预览") action:@selector(pasteQuick) keyEquivalent:@"v"].target=delegate;
    [menu addItemWithTitle:LFText(@"打开主会话") action:@selector(showMain) keyEquivalent:@""].target=delegate;
    [menu addItem:NSMenuItem.separatorItem];
    NSMenuItem *autoOpen=[menu addItemWithTitle:LFText(@"收到消息时自动打开会话") action:@selector(toggleAutoOpen) keyEquivalent:@""];autoOpen.target=delegate;autoOpen.state=delegate.autoOpenReceived?NSControlStateValueOn:NSControlStateValueOff;
    [menu addItemWithTitle:LFText(@"隐藏悬浮助手") action:@selector(toggleFloat) keyEquivalent:@""].target=delegate;
    return menu;
}
@end

@implementation LFDelegate
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
    self.autoOpenReceived=YES;
    NSData *settingsData=[NSData dataWithContentsOfFile:[self.root stringByAppendingPathComponent:@"ui-state.json"]];self.settings=settingsData?[[NSJSONSerialization JSONObjectWithData:settingsData options:NSJSONReadingMutableContainers error:nil] mutableCopy]:[NSMutableDictionary new];if(!self.settings)self.settings=[NSMutableDictionary new];
    NSMenu *menu=[NSMenu new];NSMenuItem *root=[NSMenuItem new];[menu addItem:root];NSMenu *appMenu=[[NSMenu alloc]initWithTitle:@"LocalFly"];[appMenu addItemWithTitle:LFText(@"关于 LocalFly") action:@selector(orderFrontStandardAboutPanel:) keyEquivalent:@""];[appMenu addItemWithTitle:LFText(@"偏好设置…") action:@selector(showPreferences) keyEquivalent:@","].target=self;[appMenu addItem:NSMenuItem.separatorItem];[appMenu addItemWithTitle:LFText(@"隐藏 LocalFly") action:@selector(hide:) keyEquivalent:@"h"];[appMenu addItemWithTitle:LFText(@"退出 LocalFly") action:@selector(terminate:) keyEquivalent:@"q"];root.submenu=appMenu;
    NSMenuItem *editRoot=[NSMenuItem new];[menu addItem:editRoot];NSMenu *edit=[[NSMenu alloc]initWithTitle:LFText(@"编辑")];editRoot.submenu=edit;
    [edit addItemWithTitle:LFText(@"撤销") action:@selector(undo:) keyEquivalent:@"z"];[edit addItemWithTitle:LFText(@"剪切") action:@selector(cut:) keyEquivalent:@"x"];[edit addItemWithTitle:LFText(@"复制") action:@selector(copy:) keyEquivalent:@"c"];[edit addItemWithTitle:LFText(@"粘贴") action:@selector(paste:) keyEquivalent:@"v"];[edit addItemWithTitle:LFText(@"全选") action:@selector(selectAll:) keyEquivalent:@"a"];
    NSMenuItem *windowRoot=[NSMenuItem new];[menu addItem:windowRoot];NSMenu *windowMenu=[[NSMenu alloc]initWithTitle:LFText(@"窗口")];windowRoot.submenu=windowMenu;[windowMenu addItemWithTitle:LFText(@"最小化") action:@selector(performMiniaturize:) keyEquivalent:@"m"];[windowMenu addItemWithTitle:LFText(@"关闭窗口") action:@selector(performClose:) keyEquivalent:@"w"];[NSApp setMainMenu:menu];
    NSRect frame=NSMakeRect(0,0,1080,760);self.window=[[NSWindow alloc]initWithContentRect:frame styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskMiniaturizable|NSWindowStyleMaskResizable backing:NSBackingStoreBuffered defer:NO];
    self.window.title=@"LocalFly";self.window.titleVisibility=NSWindowTitleHidden;self.window.titlebarAppearsTransparent=NO;self.window.minSize=NSMakeSize(860,600);self.window.delegate=self;self.window.releasedWhenClosed=NO;self.window.backgroundColor=[NSColor whiteColor];self.window.appearance=[NSAppearance appearanceNamed:NSAppearanceNameAqua];[self.window center];if(self.settings[@"mainFrame"]){NSRect saved=NSRectFromString(self.settings[@"mainFrame"]);if(saved.size.width>=860&&saved.size.height>=600)[self.window setFrame:saved display:NO];}
    WKWebViewConfiguration *config=[WKWebViewConfiguration new];config.websiteDataStore=WKWebsiteDataStore.nonPersistentDataStore;[config.userContentController addScriptMessageHandler:self name:@"native"];config.preferences.javaScriptCanOpenWindowsAutomatically=NO;
    self.web=[[WKWebView alloc]initWithFrame:frame configuration:config];self.web.autoresizingMask=NSViewWidthSizable|NSViewHeightSizable;self.web.navigationDelegate=self;self.web.UIDelegate=self;[self.web setValue:@NO forKey:@"drawsBackground"];self.window.contentView=self.web;
    NSURL *url=[NSURL URLWithString:self.url];self.host=url.host;self.port=url.port.stringValue;[self.web loadRequest:[NSURLRequest requestWithURL:url]];
    self.drop=[[LFDropView alloc]initWithFrame:NSMakeRect(0,0,104,104)];self.drop.autoresizingMask=NSViewWidthSizable|NSViewHeightSizable;self.panel=[[NSPanel alloc]initWithContentRect:self.drop.bounds styleMask:NSWindowStyleMaskBorderless|NSWindowStyleMaskNonactivatingPanel backing:NSBackingStoreBuffered defer:NO];self.panel.title=LFText(@"LocalFly 悬浮助手");self.panel.contentView=self.drop;self.panel.level=NSFloatingWindowLevel;self.panel.collectionBehavior=NSWindowCollectionBehaviorCanJoinAllSpaces|NSWindowCollectionBehaviorFullScreenAuxiliary;self.panel.hidesOnDeactivate=NO;self.panel.opaque=NO;self.panel.backgroundColor=NSColor.clearColor;self.panel.hasShadow=NO;self.panel.appearance=[NSAppearance appearanceNamed:NSAppearanceNameAqua];self.panel.becomesKeyOnlyIfNeeded=YES;
    NSScreen *floatScreen=NSScreen.mainScreen;NSRect visible=floatScreen.visibleFrame;
    [self.panel setFrameOrigin:NSMakePoint(NSMaxX(visible)-120,NSMidY(visible)-52)];
    if(self.settings[@"floatFrame"]){
        NSRect saved=NSRectFromString(self.settings[@"floatFrame"]);
        NSNumber *savedScreen=self.settings[@"floatScreen"];
        if(savedScreen)for(NSScreen *candidate in NSScreen.screens)if([LFScreenID(candidate)isEqual:savedScreen]){floatScreen=candidate;break;}
        visible=floatScreen.visibleFrame;NSRect safe=NSInsetRect(visible,12,12);
        NSPoint origin=NSMakePoint(fmin(NSMaxX(safe)-104,fmax(NSMinX(safe),saved.origin.x)),fmin(NSMaxY(safe)-104,fmax(NSMinY(safe),saved.origin.y)));
        [self.panel setFrameOrigin:origin];
        [self.drop restoreEdge:self.settings[@"floatEdge"] onScreen:floatScreen];
    }
    self.quick=[[LFQuickController alloc]initWithAnchor:self.panel];
    self.quick.submit=^(NSString *payload){sendAction(@"quickSend",payload);};
    __weak LFDelegate *weakSelf=self;
    self.quick.openMain=^{[weakSelf showMain];};
    self.hotkeys=[LFHotkeyController new];
    self.hotkeys.pressed=^{[weakSelf.quick sendClipboardDirect];};
    self.hotkeys.returnPressed=^{if([weakSelf.drop pointerOverBall])[weakSelf.quick sendHoveredClipboard];else [weakSelf.quick dismissClipboardPrompt];};
    self.hotkeys.returnStatusChanged=^(NSString *error){if(error.length)[weakSelf.drop setAccessibilityHelp:error];};
    self.quick.ballChanged=^(NSString *label,NSString *detail,BOOL ready){
        weakSelf.drop.clipboardLabel=label;
        weakSelf.hotkeys.returnEnabled=ready&&[weakSelf.drop pointerOverBall];
        [weakSelf.drop setAccessibilityHelp:detail];[weakSelf.drop refreshAppearance];
    };
    self.hotkeys.statusChanged=^(NSString *error){sendAction(@"hotkeyStatus",error);};
    if(![self.settings[@"floatHidden"]boolValue]){[self.panel orderFrontRegardless];}
    self.status=[NSStatusBar.systemStatusBar statusItemWithLength:NSSquareStatusItemLength];self.status.button.image=[NSImage imageWithSystemSymbolName:@"paperplane" accessibilityDescription:@"LocalFly"];self.status.button.toolTip=LFText(@"LocalFly · 局域网传送");
    NSMenu *statusMenu=[NSMenu new];[statusMenu addItemWithTitle:LFText(@"粘贴并预览发送") action:@selector(pasteQuick) keyEquivalent:@""].target=self;[statusMenu addItemWithTitle:LFText(@"打开 LocalFly") action:@selector(showMain) keyEquivalent:@""].target=self;self.floatItem=[statusMenu addItemWithTitle:(self.panel.visible?LFText(@"隐藏悬浮助手"):LFText(@"显示悬浮助手")) action:@selector(toggleFloat) keyEquivalent:@""];self.floatItem.target=self;self.autoOpenItem=[statusMenu addItemWithTitle:LFText(@"收到消息时自动打开会话") action:@selector(toggleAutoOpen) keyEquivalent:@""];self.autoOpenItem.target=self;self.autoOpenItem.state=NSControlStateValueOn;[statusMenu addItem:NSMenuItem.separatorItem];[statusMenu addItemWithTitle:LFText(@"退出 LocalFly") action:@selector(terminate:) keyEquivalent:@"q"];self.status.menu=statusMenu;
    [self showMain];
    sendAction(@"nativeReady",jsonString(@{@"mainVisible":@(self.window.visible),@"assistantVisible":@(self.panel.visible),@"frame":NSStringFromRect(self.window.frame)}));
}
- (void)showMain{if(self.window.miniaturized)[self.window deminiaturize:nil];[NSApp activateIgnoringOtherApps:YES];[self.window makeKeyAndOrderFront:nil];[self.web evaluateJavaScript:@"window.localflyRefresh && window.localflyRefresh()" completionHandler:nil];}
- (void)pasteQuick{[self.quick showClipboard];}
- (void)toggleAutoOpen{self.autoOpenReceived=!self.autoOpenReceived;self.autoOpenItem.state=self.autoOpenReceived?NSControlStateValueOn:NSControlStateValueOff;sendAction(@"autoOpen",self.autoOpenReceived?@"true":@"false");}
- (void)showPreferences{[self showMain];[self.web evaluateJavaScript:@"window.localflyShowPreferences && window.localflyShowPreferences()" completionHandler:nil];}
- (void)focusLatest:(NSString *)peer{self.pendingFocusPeer=peer;[self showMain];[self applyPendingFocus];}
- (void)applyPendingFocus{
    if(!self.pendingFocusPeer.length||self.web.loading)return;
    NSString *peer=self.pendingFocusPeer;
    NSString *script=[NSString stringWithFormat:@"typeof window.localflyFocusLatest === 'function' ? (window.localflyFocusLatest(%@.peer), true) : false",jsonString(@{@"peer":peer})];
    [self.web evaluateJavaScript:script completionHandler:^(id value,NSError *error){if(!error&&[value boolValue]&&[self.pendingFocusPeer isEqualToString:peer])self.pendingFocusPeer=nil;}];
}
- (void)saveSettings{
    if(!self.settings||!self.panel)return;
    self.settings[@"mainFrame"]=NSStringFromRect(self.window.frame);
    self.settings[@"floatFrame"]=NSStringFromRect(self.panel.frame);
    self.settings[@"floatEdge"]=self.drop.edge?:@"";
    NSNumber *screenID=LFScreenID([self.drop screenForFloatingWindow]);
    if(screenID)self.settings[@"floatScreen"]=screenID;
    self.settings[@"floatHidden"]=@(!self.panel.visible);
    NSData *data=[NSJSONSerialization dataWithJSONObject:self.settings options:0 error:nil];
    NSString *path=[self.root stringByAppendingPathComponent:@"ui-state.json"];
    [data writeToFile:path atomically:YES];
    [[NSFileManager defaultManager]setAttributes:@{NSFilePosixPermissions:@0600} ofItemAtPath:path error:nil];
}
- (void)windowDidMove:(NSNotification *)note{[self saveSettings];}
- (void)windowDidResize:(NSNotification *)note{[self saveSettings];}
- (void)setAssistantVisible:(BOOL)visible{
    if(!visible){
        [NSObject cancelPreviousPerformRequestsWithTarget:self.drop selector:@selector(activateAfterClick) object:nil];
        [self.quick dismissClipboardPrompt];
        self.hotkeys.returnEnabled=NO;
        [self.drop collapseIfNeeded];
    }
    if(visible!=self.panel.visible){
        if(visible)[self.panel orderFrontRegardless];else [self.panel orderOut:nil];
        [self saveSettings];
    }
    self.floatItem.title=LFText(visible?@"隐藏悬浮助手":@"显示悬浮助手");
}
- (void)toggleFloat{[self setAssistantVisible:!self.panel.visible];sendAction(@"assistantVisible",self.panel.visible?@"true":@"false");}
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)sender{return NO;}
- (BOOL)applicationShouldHandleReopen:(NSApplication *)sender hasVisibleWindows:(BOOL)flag{[self showMain];return YES;}
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender{if(!self.quitting){self.quitting=YES;[self.quick dismissClipboardPrompt];[self.hotkeys stop];[self saveSettings];sendAction(@"quit",@"");}return NSTerminateLater;}
- (void)webView:(WKWebView *)webView decidePolicyForNavigationAction:(WKNavigationAction *)action decisionHandler:(void (^)(WKNavigationActionPolicy))decisionHandler{
    NSURL *u=action.request.URL;BOOL same=[u.scheme isEqual:@"http"]&&[u.host isEqual:self.host]&&[u.port.stringValue isEqual:self.port];decisionHandler(same?WKNavigationActionPolicyAllow:WKNavigationActionPolicyCancel);
}
- (void)webView:(WKWebView *)webView didFinishNavigation:(WKNavigation *)navigation{sendAction(@"uiLoaded",@"LocalFly interface loaded");[self applyPendingFocus];}
- (void)webView:(WKWebView *)webView didFailNavigation:(WKNavigation *)navigation withError:(NSError *)error{sendAction(@"uiError",error.localizedDescription);}
- (void)webView:(WKWebView *)webView didFailProvisionalNavigation:(WKNavigation *)navigation withError:(NSError *)error{sendAction(@"uiError",error.localizedDescription);}
- (void)userContentController:(WKUserContentController *)controller didReceiveScriptMessage:(WKScriptMessage *)message{
    if(!message.frameInfo.mainFrame||![message.body isKindOfClass:NSDictionary.class])return;
    NSURL *url=message.frameInfo.request.URL;if(![url.host isEqual:self.host]||![url.port.stringValue isEqual:self.port])return;
    NSDictionary *body=message.body;NSString *action=body[@"action"];NSString *value=[body[@"id"] isKindOfClass:NSString.class]?body[@"id"]:@"";
    if([action isEqual:@"choose"]){NSOpenPanel *panel=[NSOpenPanel openPanel];panel.canChooseFiles=YES;panel.canChooseDirectories=NO;panel.allowsMultipleSelection=YES;[panel beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse result){if(result==NSModalResponseOK){NSMutableArray *paths=[NSMutableArray new];for(NSURL *u in panel.URLs){[paths addObject:u.path];}sendAction(@"files",jsonString(paths));}}];}
    else if([action isEqual:@"save"]){NSString *name=[body[@"name"] isKindOfClass:NSString.class]?body[@"name"]:LFText(@"文件");NSSavePanel *panel=[NSSavePanel savePanel];panel.nameFieldStringValue=name;[panel beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse result){if(result==NSModalResponseOK)sendAction(@"save",jsonString(@{@"id":value,@"path":panel.URL.path}));}];}
    else if([action isEqual:@"copy"]){NSString *text=[body[@"text"] isKindOfClass:NSString.class]?body[@"text"]:@"";[NSPasteboard.generalPasteboard clearContents];[NSPasteboard.generalPasteboard setString:text forType:NSPasteboardTypeString];}
    else if([action isEqual:@"float"]){[self toggleFloat];}
    else if([action isEqual:@"hotkeyCapture"]){self.hotkeys.capturing=[body[@"enabled"]boolValue];}
    else if([action isEqual:@"open"]||[action isEqual:@"reveal"]||[action isEqual:@"data"]){sendAction(action,value);}
}
@end

void lfRun(const char *url,const char *root){@autoreleasepool{[NSApplication sharedApplication];delegate=[LFDelegate new];delegate.url=[NSString stringWithUTF8String:url];delegate.root=[NSString stringWithUTF8String:root];NSApp.delegate=delegate;[NSApp run];}}
void lfUpdate(const char *json){@autoreleasepool{NSString *value=[NSString stringWithUTF8String:json];dispatch_async(dispatch_get_main_queue(),^{if(!delegate.drop)return;NSDictionary *s=[NSJSONSerialization JSONObjectWithData:[value dataUsingEncoding:NSUTF8StringEncoding] options:0 error:nil];if(s[@"showAssistant"])[delegate setAssistantVisible:[s[@"showAssistant"]boolValue]];delegate.drop.online=[s[@"online"]boolValue];delegate.drop.target=s[@"target"]?:LFText(@"尚未连接设备");delegate.drop.detail=s[@"detail"]?:@"";delegate.drop.progress=s[@"progress"]?[s[@"progress"]doubleValue]:-1;delegate.autoOpenReceived=s[@"autoOpenReceived"]?[s[@"autoOpenReceived"]boolValue]:YES;delegate.autoOpenItem.state=delegate.autoOpenReceived?NSControlStateValueOn:NSControlStateValueOff;if(!delegate.autoOpenReceived)delegate.pendingFocusPeer=nil;[delegate.quick applyState:s];[delegate.hotkeys applyShortcut:s[@"clipboardShortcut"]];[delegate.drop updateExpansion:YES];});}}
void lfAlert(const char *message,int error){@autoreleasepool{NSString *value=[NSString stringWithUTF8String:message];dispatch_async(dispatch_get_main_queue(),^{if(delegate.quitting)return;if(error)[delegate showMain];NSDictionary *payload=@{@"message":value,@"error":@(error!=0)};NSString *js=[NSString stringWithFormat:@"window.nativeNotice && window.nativeNotice(%@)",jsonString(payload)];[delegate.web evaluateJavaScript:js completionHandler:nil];});}}
void lfOpen(const char *path,int reveal){NSString *value=[NSString stringWithUTF8String:path];dispatch_async(dispatch_get_main_queue(),^{NSURL *u=[NSURL fileURLWithPath:value];if(reveal){[NSWorkspace.sharedWorkspace activateFileViewerSelectingURLs:@[u]];}else{[NSWorkspace.sharedWorkspace openURL:u];}});}
void lfShow(void){dispatch_async(dispatch_get_main_queue(),^{[delegate showMain];});}
void lfQuit(void){dispatch_async(dispatch_get_main_queue(),^{[NSApp performSelector:@selector(terminate:) withObject:nil afterDelay:0];});}
void lfFinishQuit(void){dispatch_async(dispatch_get_main_queue(),^{[NSApp replyToApplicationShouldTerminate:YES];});}
void lfFocusLatest(const char *peer){@autoreleasepool{NSString *value=[NSString stringWithUTF8String:peer];dispatch_async(dispatch_get_main_queue(),^{[delegate focusLatest:value];});}}
void lfQuickResult(const char *request,const char *error){@autoreleasepool{NSString *requestID=[NSString stringWithUTF8String:request];NSString *detail=[NSString stringWithUTF8String:error];dispatch_async(dispatch_get_main_queue(),^{[delegate.quick completeRequest:requestID error:detail];});}}
void lfQuickQueued(const char *request){@autoreleasepool{NSString *requestID=[NSString stringWithUTF8String:request];dispatch_async(dispatch_get_main_queue(),^{[delegate.quick markQueued:requestID];});}}

void lfSetLocale(const char *json){@autoreleasepool{
    NSString *value=[NSString stringWithUTF8String:json];
    void (^apply)(void)=^{
        NSDictionary *previous=LFTranslations;
        NSDictionary *next=[NSJSONSerialization JSONObjectWithData:[value dataUsingEncoding:NSUTF8StringEncoding] options:0 error:nil];
        if(![next isKindOfClass:NSDictionary.class])return;
        LFTranslations=next;
        LFLocalizeMenu(NSApp.mainMenu,previous);LFLocalizeMenu(delegate.status.menu,previous);
        [delegate.drop setAccessibilityLabel:LFText(@"LocalFly 悬浮传送助手")];
        delegate.status.button.toolTip=LFText(@"LocalFly · 局域网传送");
        [delegate.drop refreshAppearance];
        [delegate.quick refreshLocalization:previous];
    };
    if(NSThread.isMainThread)apply();else dispatch_async(dispatch_get_main_queue(),apply);
}}
