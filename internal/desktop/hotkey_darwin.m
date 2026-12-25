#import "hotkey_darwin.h"
#import "localization_darwin.h"
#import <Carbon/Carbon.h>

@interface LFHotkeyController ()
@property EventHotKeyRef hotkey;
@property EventHotKeyRef returnKey;
@property EventHotKeyRef enterKey;
@property EventHandlerRef handler;
@property(strong) NSDictionary *requested;
@property NSTimeInterval lastPressed;
@end

static OSStatus LFHotkeyPressed(EventHandlerCallRef next,EventRef event,void *context){
 LFHotkeyController *controller=(__bridge LFHotkeyController *)context;
 EventHotKeyID identifier={0};
 if(GetEventParameter(event,kEventParamDirectObject,typeEventHotKeyID,NULL,sizeof(identifier),NULL,&identifier)!=noErr||identifier.signature!=0x4C466C79)return eventNotHandledErr;
 if(identifier.id==2||identifier.id==3){
  if(controller.returnEnabled&&!controller.capturing&&controller.returnPressed)controller.returnPressed();
  return noErr;
 }
 if(identifier.id!=1)return eventNotHandledErr;
 NSTimeInterval now=NSProcessInfo.processInfo.systemUptime;
 if(!controller.capturing&&now-controller.lastPressed>0.8){controller.lastPressed=now;if(controller.pressed)controller.pressed();}
 return noErr;
}

@implementation LFHotkeyController
@synthesize capturing=_capturing;
@synthesize returnEnabled=_returnEnabled;
- (void)setReturnEnabled:(BOOL)enabled{
 if(enabled&&self.capturing)return;
 if(_returnEnabled==enabled)return;_returnEnabled=enabled;
 if(self.returnKey){UnregisterEventHotKey(self.returnKey);self.returnKey=NULL;}
 if(self.enterKey){UnregisterEventHotKey(self.enterKey);self.enterKey=NULL;}
 if(!enabled||self.capturing)return;
 OSStatus result=noErr;
 if(!self.handler){EventTypeSpec type={kEventClassKeyboard,kEventHotKeyPressed};EventHandlerRef handler=NULL;result=InstallEventHandler(GetApplicationEventTarget(),LFHotkeyPressed,1,&type,(__bridge void *)self,&handler);self.handler=handler;}
 EventHotKeyRef returnKey=NULL,enterKey=NULL;
 if(result==noErr)result=RegisterEventHotKey(kVK_Return,0,(EventHotKeyID){0x4C466C79,2},GetApplicationEventTarget(),0,&returnKey);
 if(result==noErr)result=RegisterEventHotKey(kVK_ANSI_KeypadEnter,0,(EventHotKeyID){0x4C466C79,3},GetApplicationEventTarget(),0,&enterKey);
 if(result!=noErr){if(returnKey)UnregisterEventHotKey(returnKey);if(enterKey)UnregisterEventHotKey(enterKey);_returnEnabled=NO;}
 else{self.returnKey=returnKey;self.enterKey=enterKey;}
 if(self.returnStatusChanged)self.returnStatusChanged(result==noErr?@"":LFText(@"回车被占用，可单击发送或使用全局快捷键"));
}
- (void)setCapturing:(BOOL)capturing{
 if(_capturing==capturing)return;_capturing=capturing;
 if(capturing){self.returnEnabled=NO;if(self.hotkey){UnregisterEventHotKey(self.hotkey);self.hotkey=NULL;}}
 else{NSDictionary *shortcut=self.requested;self.requested=nil;if(shortcut)[self applyShortcut:shortcut];}
}
- (void)applyShortcut:(NSDictionary *)shortcut{
 if(self.capturing){self.requested=[shortcut copy];return;}
 if([self.requested isEqualToDictionary:shortcut])return;self.requested=[shortcut copy];
 if(self.hotkey){UnregisterEventHotKey(self.hotkey);self.hotkey=NULL;}
 NSString *key=shortcut[@"key"];UInt32 modifiers=[shortcut[@"modifiers"]unsignedIntValue];
 NSDictionary *codes=@{@"A":@0,@"S":@1,@"D":@2,@"F":@3,@"H":@4,@"G":@5,@"Z":@6,@"X":@7,@"C":@8,@"V":@9,@"B":@11,@"Q":@12,@"W":@13,@"E":@14,@"R":@15,@"Y":@16,@"T":@17,@"1":@18,@"2":@19,@"3":@20,@"4":@21,@"6":@22,@"5":@23,@"9":@25,@"7":@26,@"8":@28,@"0":@29,@"O":@31,@"U":@32,@"I":@34,@"P":@35,@"L":@37,@"J":@38,@"K":@40,@"N":@45,@"M":@46};
 OSStatus result=noErr;
 if(!self.handler){EventTypeSpec type={kEventClassKeyboard,kEventHotKeyPressed};EventHandlerRef handler=NULL;result=InstallEventHandler(GetApplicationEventTarget(),LFHotkeyPressed,1,&type,(__bridge void *)self,&handler);self.handler=handler;}
 if(!codes[key])result=paramErr;
 if(result==noErr){
  UInt32 flags=((modifiers&1)?cmdKey:0)|((modifiers&2)?optionKey:0)|((modifiers&4)?controlKey:0)|((modifiers&8)?shiftKey:0);
  EventHotKeyID identifier={0x4C466C79,1};EventHotKeyRef hotkey=NULL;
  result=RegisterEventHotKey([codes[key]unsignedIntValue],flags,identifier,GetApplicationEventTarget(),0,&hotkey);self.hotkey=hotkey;
 }
 if(self.statusChanged)self.statusChanged(result==noErr?@"":[NSString stringWithFormat:LFText(@"快捷键被占用或无法注册（%d），请在偏好设置更换组合。"),(int)result]);
}
- (void)stop{self.returnEnabled=NO;if(self.hotkey){UnregisterEventHotKey(self.hotkey);self.hotkey=NULL;}if(self.handler){RemoveEventHandler(self.handler);self.handler=NULL;}}
- (void)dealloc{[self stop];}
@end
