// PubCraft native Universal 2 app launcher. MIT — PubCraft Contributors.
// Keep this AppKit executable: system applets may require a newer macOS.
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <stdio.h>
#import <errno.h>
#import <string.h>

@interface PCLauncher : NSObject <NSApplicationDelegate, NSWindowDelegate, WKNavigationDelegate, WKUIDelegate, WKDownloadDelegate>
@property(nonatomic, strong) NSTask *task;
@property(nonatomic, strong) NSPipe *inputPipe;
@property(nonatomic, strong) NSWindow *mainWindow;
@property(nonatomic, strong) WKWebView *editor;
@property(nonatomic, strong) NSMutableSet<NSWindow *> *secondaryWindows;
@property(nonatomic, strong) NSMapTable<WKDownload *, NSDictionary *> *downloads;
@property(nonatomic, copy) NSString *initialPath;
@property(nonatomic, copy) NSString *pendingPath;
@property(nonatomic) NSInteger port;
@property(nonatomic) BOOL started;
@property(nonatomic) BOOL editorReady;
@property(nonatomic) BOOL startupFailed;
@property(nonatomic) BOOL shuttingDown;
@property(nonatomic) BOOL closePending;
@property(nonatomic) BOOL openingPath;
@property(nonatomic) NSUInteger closeGeneration;
@property(nonatomic, strong) id closeKeyMonitor;
@property(nonatomic, strong) id linkEventMonitor;
@property(nonatomic, weak) NSWindow *lastLinkWindow;
@property(nonatomic) NSTimeInterval lastLinkEventTime;
@property(nonatomic) int exitStatus;
@end

@implementation PCLauncher
- (instancetype)init {
    if ((self = [super init])) {
        _secondaryWindows = [NSMutableSet set];
        _downloads = [NSMapTable strongToStrongObjectsMapTable];
    }
    return self;
}

- (void)showError:(NSString *)title detail:(NSString *)detail {
    NSAlert *alert = [NSAlert new];
    alert.alertStyle = NSAlertStyleWarning;
    alert.messageText = title;
    alert.informativeText = detail ?: @"";
    [alert addButtonWithTitle:@"OK"];
    [alert runModal];
}

- (BOOL)isLocalURL:(NSURL *)url {
    if (!url || ![url.scheme.lowercaseString isEqualToString:@"http"] ||
        ![url.host isEqualToString:@"127.0.0.1"] || url.user || url.password ||
        !url.port || url.port.integerValue != self.port || self.port == 0) return NO;
    return YES;
}

- (BOOL)isEditorURL:(NSURL *)url {
    return [self isLocalURL:url] && [url.path isEqualToString:@"/"] && !url.query && !url.fragment;
}

- (void)startupError:(NSString *)detail {
    if (self.startupFailed || self.shuttingDown || self.editorReady) return;
    self.startupFailed = YES;
    self.exitStatus = 1;
    [self showError:@"PubCraft could not start" detail:detail];
    [NSApp terminate:nil];
}

- (void)installMenus {
    NSMenu *bar = [NSMenu new];
    NSMenuItem *appItem = [[NSMenuItem alloc] initWithTitle:@"PubCraft" action:nil keyEquivalent:@""];
    [bar addItem:appItem];
    NSMenu *app = [[NSMenu alloc] initWithTitle:@"PubCraft"];
    [app addItemWithTitle:@"Quit PubCraft" action:@selector(terminate:) keyEquivalent:@"q"];
    appItem.submenu = app;
    NSMenuItem *fileItem = [[NSMenuItem alloc] initWithTitle:@"File" action:nil keyEquivalent:@""];
    [bar addItem:fileItem];
    NSMenu *file = [[NSMenu alloc] initWithTitle:@"File"];
    [file addItemWithTitle:@"Close Window" action:@selector(performClose:) keyEquivalent:@"w"];
    fileItem.submenu = file;
    NSMenuItem *editItem = [[NSMenuItem alloc] initWithTitle:@"Edit" action:nil keyEquivalent:@""];
    [bar addItem:editItem];
    NSMenu *edit = [[NSMenu alloc] initWithTitle:@"Edit"];
    [edit addItemWithTitle:@"Undo" action:@selector(undo:) keyEquivalent:@"z"];
    NSMenuItem *redo = [edit addItemWithTitle:@"Redo" action:@selector(redo:) keyEquivalent:@"Z"];
    redo.keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagShift;
    [edit addItem:NSMenuItem.separatorItem];
    [edit addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
    [edit addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
    [edit addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
    [edit addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];
    editItem.submenu = edit;
    NSApp.mainMenu = bar;
}

- (NSWindow *)windowForWebView:(WKWebView *)view title:(NSString *)title {
    NSWindow *window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 1150, 800)
        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
        backing:NSBackingStoreBuffered defer:NO];
    window.title = title;
    window.releasedWhenClosed = NO;
    window.delegate = self;
    window.contentView = view;
    view.navigationDelegate = self;
    view.UIDelegate = self;
    [window center];
    return window;
}

- (void)openPendingPath {
    if (!self.pendingPath || !self.editorReady || ![self isEditorURL:self.editor.URL]) return;
    if (self.closePending || self.openingPath) {
        self.pendingPath = nil;
        [self showError:@"Could not open project" detail:@"PubCraft is busy. Use Open in PubCraft to select the project."];
        return;
    }
    self.openingPath = YES;
    NSString *path = self.pendingPath;
    self.pendingPath = nil;
    [self.editor callAsyncJavaScript:@"if (typeof openRecentProject !== 'function' || typeof initialStateReady === 'undefined') throw new Error('Editor not ready'); await initialStateReady; if (isProjectSwitching || isBuilding) return false; await openRecentProject(path); return true;"
        arguments:@{ @"path": path } inFrame:nil inContentWorld:WKContentWorld.pageWorld
        completionHandler:^(id result, NSError *error) {
            self.openingPath = NO;
            if (error || ![result isKindOfClass:NSNumber.class] || ![result boolValue])
                [self showError:@"Could not open project" detail:@"PubCraft may be busy. Use Open in PubCraft to select the project."];
        }];
}

- (void)startEditorAtPort:(NSInteger)port {
    if (self.port || self.startupFailed || self.shuttingDown) return;
    self.port = port;
    WKWebViewConfiguration *configuration = [WKWebViewConfiguration new];
    configuration.preferences.javaScriptCanOpenWindowsAutomatically = YES;
    self.editor = [[WKWebView alloc] initWithFrame:NSZeroRect configuration:configuration];
    self.mainWindow = [self windowForWebView:self.editor title:@"PubCraft"];
    [self.mainWindow makeKeyAndOrderFront:nil];
    [NSApp activateIgnoringOtherApps:YES];
    NSURL *url = [NSURL URLWithString:[NSString stringWithFormat:@"http://127.0.0.1:%ld/", (long)port]];
    [self.editor loadRequest:[NSURLRequest requestWithURL:url]];
}

- (void)startChild {
    if (self.started) return;
    self.started = YES;
    NSURL *directory = [NSBundle.mainBundle.executableURL URLByDeletingLastPathComponent];
    self.task = [NSTask new];
    self.task.executableURL = [directory URLByAppendingPathComponent:@"pubcraftgui"];
    // Open Finder/argv paths through the existing guarded project transition;
    // unlike a raw vault argument this also imports supported manuscript files.
    self.task.arguments = @[];
    if (self.initialPath) self.pendingPath = self.initialPath;
    NSMutableDictionary *env = [NSProcessInfo.processInfo.environment mutableCopy];
    env[@"PUBCRAFTGUI_LAUNCHER_CHILD"] = @"1";
    env[@"PUBCRAFTGUI_NO_BROWSER"] = @"1";
    env[@"PUBCRAFTGUI_LISTEN"] = @"127.0.0.1:0";
    self.task.environment = env;
    self.inputPipe = [NSPipe pipe];
    self.task.standardInput = self.inputPipe;
    NSPipe *output = [NSPipe pipe];
    self.task.standardOutput = output;
    self.task.standardError = NSFileHandle.fileHandleWithStandardError;
    __weak PCLauncher *weakSelf = self;
    self.task.terminationHandler = ^(NSTask *task) {
        dispatch_async(dispatch_get_main_queue(), ^{
            PCLauncher *owner = weakSelf;
            if (!owner || owner.shuttingDown || owner.startupFailed) return;
            if (!owner.editorReady) {
                [owner startupError:[NSString stringWithFormat:@"The local server exited before the editor was ready (status %d).", task.terminationStatus]];
            } else {
                [owner showError:@"PubCraft server stopped" detail:@"The editor remains open so you can copy unsaved text. Saving requires restarting PubCraft."];
            }
        });
    };
    NSError *error = nil;
    if (![self.task launchAndReturnError:&error]) {
        [self startupError:error.localizedDescription];
        return;
    }
    // Drain stdout for the entire child lifetime. Parse only complete bounded lines.
    NSFileHandle *reader = output.fileHandleForReading;
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
        NSMutableData *buffer = [NSMutableData data];
        for (;;) {
            NSData *chunk = [reader availableData];
            if (!chunk.length) break;
            [buffer appendData:chunk];
            const unsigned char *bytes = buffer.bytes;
            NSUInteger start = 0;
            for (NSUInteger i = 0; i < buffer.length; i++) {
                if (bytes[i] != '\n') continue;
                NSData *lineData = [buffer subdataWithRange:NSMakeRange(start, i - start)];
                NSString *line = [[NSString alloc] initWithData:lineData encoding:NSUTF8StringEncoding];
                if ([line hasPrefix:@"PubCraft GUI: "]) {
                    NSRegularExpression *re = [NSRegularExpression regularExpressionWithPattern:@"^PubCraft GUI: http://127\\.0\\.0\\.1:([1-9][0-9]{0,4})$" options:0 error:nil];
                    NSTextCheckingResult *match = [re firstMatchInString:line options:0 range:NSMakeRange(0, line.length)];
                    NSInteger port = match ? [[line substringWithRange:[match rangeAtIndex:1]] integerValue] : 0;
                    dispatch_async(dispatch_get_main_queue(), ^{
                        PCLauncher *owner = weakSelf;
                        if (port > 0 && port <= 65535) [owner startEditorAtPort:port];
                        else [owner startupError:@"The local server announced an invalid address."];
                    });
                }
                start = i + 1;
            }
            if (start) [buffer replaceBytesInRange:NSMakeRange(0, start) withBytes:NULL length:0];
            if (buffer.length > 65536) {
                dispatch_async(dispatch_get_main_queue(), ^{ [weakSelf startupError:@"The local server sent an invalid readiness message."]; });
                [buffer setLength:0];
            }
        }
    });
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 30 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
        PCLauncher *owner = weakSelf;
        if (owner && !owner.editorReady) [owner startupError:@"Timed out waiting for the local editor to load."];
    });
}

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    (void)notification;
    [self installMenus];
    // NavigationTypeLinkActivated alone can also arise from script-generated
    // clicks. Require a recent physical-style mouse or activation-key event in
    // the editor window before handing an external link to the OS.
    __weak PCLauncher *weakSelf = self;
    self.linkEventMonitor = [NSEvent addLocalMonitorForEventsMatchingMask:(NSEventMaskLeftMouseUp | NSEventMaskKeyDown) handler:^NSEvent *(NSEvent *event) {
        PCLauncher *owner = weakSelf;
        if (owner && event.window == owner.mainWindow &&
            (event.type == NSEventTypeLeftMouseUp || event.keyCode == 36 || event.keyCode == 76 || event.keyCode == 49)) {
            owner.lastLinkWindow = event.window;
            owner.lastLinkEventTime = NSProcessInfo.processInfo.systemUptime;
        }
        return event;
    }];
    [self startChild];
}

- (void)application:(NSApplication *)application openFiles:(NSArray<NSString *> *)filenames {
    NSString *path = filenames.firstObject;
    if (path) {
        if (!self.started) self.initialPath = path;
        else {
            self.pendingPath = path;
            [self.mainWindow makeKeyAndOrderFront:nil];
            [NSApp activateIgnoringOtherApps:YES];
            [self openPendingPath];
        }
    }
    [application replyToOpenOrPrint:NSApplicationDelegateReplySuccess];
}

- (BOOL)applicationShouldHandleReopen:(NSApplication *)application hasVisibleWindows:(BOOL)visible {
    (void)application; (void)visible;
    [self.mainWindow makeKeyAndOrderFront:nil];
    [NSApp activateIgnoringOtherApps:YES];
    return YES;
}

- (BOOL)windowShouldClose:(NSWindow *)window {
    if (window == self.mainWindow) { [NSApp terminate:nil]; return NO; }
    return YES;
}
- (void)windowWillClose:(NSNotification *)notification {
    [self.secondaryWindows removeObject:notification.object];
}

- (void)finishCloseCheck:(BOOL)saved generation:(NSUInteger)generation {
    if (!self.closePending || generation != self.closeGeneration) return;
    self.closePending = NO;
    if (self.closeKeyMonitor) {
        [NSEvent removeMonitor:self.closeKeyMonitor];
        self.closeKeyMonitor = nil;
    }
    self.mainWindow.ignoresMouseEvents = NO;
    if (!saved) {
        NSAlert *alert = [NSAlert new];
        alert.alertStyle = NSAlertStyleWarning;
        alert.messageText = @"Could not confirm that your work is saved";
        alert.informativeText = @"Keep PubCraft open to resolve the save problem or copy your work. Discarding may permanently lose unsaved chapter and note changes.";
        [alert addButtonWithTitle:@"Keep Open"];
        [alert addButtonWithTitle:@"Discard Unsaved Changes and Quit"];
        saved = [alert runModal] == NSAlertSecondButtonReturn;
    }
    if (saved) self.shuttingDown = YES;
    [NSApp replyToApplicationShouldTerminate:saved];
}

- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender {
    (void)sender;
    if (self.shuttingDown || self.startupFailed || !self.editor) return NSTerminateNow;
    if (self.closePending) return NSTerminateCancel;
    if (self.openingPath) {
        [self showError:@"PubCraft is opening a project" detail:@"Wait for the project operation to finish before quitting."];
        return NSTerminateCancel;
    }
    self.closePending = YES;
    NSUInteger generation = ++self.closeGeneration;
    self.mainWindow.ignoresMouseEvents = YES;
    [self.mainWindow makeFirstResponder:nil];
    __weak NSWindow *editorWindow = self.mainWindow;
    self.closeKeyMonitor = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyDown handler:^NSEvent *(NSEvent *event) {
        return event.window == editorWindow ? nil : event;
    }];
    if (!self.editorReady || ![self isEditorURL:self.editor.URL]) {
        dispatch_async(dispatch_get_main_queue(), ^{ [self finishCloseCheck:NO generation:generation]; });
    } else {
        [self.editor callAsyncJavaScript:@"if (typeof flushSave !== 'function' || typeof flushNoteSave !== 'function' || isProjectSwitching || isBuilding || activeProjectMutations > 0) return false; return (await flushSave()) && (await flushNoteSave());"
            arguments:@{} inFrame:nil inContentWorld:WKContentWorld.pageWorld
            completionHandler:^(id result, NSError *error) {
                [self finishCloseCheck:(!error && [result isKindOfClass:NSNumber.class] && [result boolValue]) generation:generation];
            }];
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 30 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
            [self finishCloseCheck:NO generation:generation];
        });
    }
    return NSTerminateLater;
}

- (void)applicationWillTerminate:(NSNotification *)notification {
    (void)notification;
    self.shuttingDown = YES;
    if (self.linkEventMonitor) [NSEvent removeMonitor:self.linkEventMonitor];
    [self.inputPipe.fileHandleForWriting closeFile];
}

#pragma mark Navigation
- (void)webView:(WKWebView *)webView decidePolicyForNavigationAction:(WKNavigationAction *)action decisionHandler:(void (^)(WKNavigationActionPolicy))decisionHandler {
    NSURL *url = action.request.URL;
    BOOL local = [self isLocalURL:url];
    BOOL subframe = action.targetFrame && !action.targetFrame.mainFrame;
    if (subframe && [url.scheme.lowercaseString isEqualToString:@"about"] &&
        ([url.absoluteString isEqualToString:@"about:blank"] || [url.absoluteString isEqualToString:@"about:srcdoc"])) {
        decisionHandler(WKNavigationActionPolicyAllow); return;
    }
    if (!local) {
        NSString *scheme = url.scheme.lowercaseString;
        NSTimeInterval elapsed = NSProcessInfo.processInfo.systemUptime - self.lastLinkEventTime;
        if (webView == self.editor && [self isEditorURL:webView.URL] && action.sourceFrame.mainFrame &&
            action.navigationType == WKNavigationTypeLinkActivated && self.lastLinkWindow == webView.window &&
            self.lastLinkEventTime > 0 && elapsed >= 0 && elapsed < 1.5 &&
            ([scheme isEqualToString:@"http"] || [scheme isEqualToString:@"https"])) {
            self.lastLinkEventTime = 0;
            [NSWorkspace.sharedWorkspace openURL:url];
        }
        decisionHandler(WKNavigationActionPolicyCancel); return;
    }
    if (webView == self.editor && !self.editorReady && action.targetFrame.mainFrame && ![self isEditorURL:url]) {
        decisionHandler(WKNavigationActionPolicyCancel); return;
    }
    if (action.shouldPerformDownload) { decisionHandler(WKNavigationActionPolicyDownload); return; }
    // Never replace a live editor, including by server redirects. Downloads are
    // allowed to reach response policy; all other app popups use a new window.
    if (webView == self.editor && self.editorReady && action.targetFrame.mainFrame &&
        ![url.path hasPrefix:@"/api/publication-preview/"]) {
        decisionHandler(WKNavigationActionPolicyCancel); return;
    }
    decisionHandler(WKNavigationActionPolicyAllow);
}

- (void)webView:(WKWebView *)webView decidePolicyForNavigationResponse:(WKNavigationResponse *)navigationResponse decisionHandler:(void (^)(WKNavigationResponsePolicy))decisionHandler {
    NSURLResponse *response = navigationResponse.response;
    NSURL *url = response.URL;
    if (!navigationResponse.forMainFrame && ([url.absoluteString isEqualToString:@"about:blank"] || [url.absoluteString isEqualToString:@"about:srcdoc"])) {
        decisionHandler(WKNavigationResponsePolicyAllow); return;
    }
    if (![self isLocalURL:url]) { decisionHandler(WKNavigationResponsePolicyCancel); return; }
    if (webView == self.editor && navigationResponse.forMainFrame && !self.editorReady && ![self isEditorURL:url]) {
        decisionHandler(WKNavigationResponsePolicyCancel); return;
    }
    NSString *disposition = @"";
    if ([response isKindOfClass:NSHTTPURLResponse.class]) {
        disposition = [(NSHTTPURLResponse *)response valueForHTTPHeaderField:@"Content-Disposition"] ?: @"";
    }
    if ([disposition.lowercaseString hasPrefix:@"attachment"]) {
        decisionHandler(WKNavigationResponsePolicyDownload); return;
    }
    if (webView == self.editor && navigationResponse.forMainFrame && self.editorReady) {
        decisionHandler(WKNavigationResponsePolicyCancel); return;
    }
    decisionHandler(WKNavigationResponsePolicyAllow);
}

- (void)webView:(WKWebView *)webView navigationAction:(WKNavigationAction *)action didBecomeDownload:(WKDownload *)download {
    (void)webView; (void)action; download.delegate = self;
}
- (void)webView:(WKWebView *)webView navigationResponse:(WKNavigationResponse *)response didBecomeDownload:(WKDownload *)download {
    (void)webView; (void)response; download.delegate = self;
}
- (void)webView:(WKWebView *)webView didFinishNavigation:(WKNavigation *)navigation {
    (void)navigation;
    if (webView != self.editor || self.editorReady || ![self isEditorURL:webView.URL]) return;
    [webView evaluateJavaScript:@"!!document.getElementById('ta') && typeof flushSave === 'function' && typeof flushNoteSave === 'function'" completionHandler:^(id result, NSError *error) {
        if (error || ![result isKindOfClass:NSNumber.class] || ![result boolValue] || ![self isEditorURL:webView.URL]) {
            [self startupError:@"The local editor did not load correctly."]; return;
        }
        self.editorReady = YES;
        fprintf(stderr, "PUBCRAFT_LAUNCHER_EDITOR_READY\n");
        fflush(stderr);
        [self openPendingPath];
    }];
}
- (void)webView:(WKWebView *)webView didFailProvisionalNavigation:(WKNavigation *)navigation withError:(NSError *)error {
    (void)navigation;
    if (webView == self.editor && !self.editorReady) [self startupError:error.localizedDescription];
    else if (webView != self.editor && !(error.code == NSURLErrorCancelled && [error.domain isEqualToString:NSURLErrorDomain]))
        [self showError:@"Preview could not load" detail:error.localizedDescription];
}
- (void)webView:(WKWebView *)webView didFailNavigation:(WKNavigation *)navigation withError:(NSError *)error {
    (void)navigation;
    if (webView == self.editor && !self.editorReady) [self startupError:error.localizedDescription];
    else if (webView != self.editor && !(error.code == NSURLErrorCancelled && [error.domain isEqualToString:NSURLErrorDomain]))
        [self showError:@"Preview could not load" detail:error.localizedDescription];
}
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)webView {
    if (webView == self.editor) [self showError:@"Editor process stopped" detail:@"The editor process stopped unexpectedly. Unsaved changes may have been lost; restart PubCraft after checking your files."];
    else [self showError:@"Preview process stopped" detail:@"Close the preview and open it again."];
}

#pragma mark Web UI
- (WKWebView *)webView:(WKWebView *)webView createWebViewWithConfiguration:(WKWebViewConfiguration *)configuration forNavigationAction:(WKNavigationAction *)action windowFeatures:(WKWindowFeatures *)features {
    (void)webView; (void)features;
    if (![self isLocalURL:action.request.URL]) return nil;
    configuration.preferences.javaScriptCanOpenWindowsAutomatically = YES;
    WKWebView *view = [[WKWebView alloc] initWithFrame:NSZeroRect configuration:configuration];
    NSWindow *window = [self windowForWebView:view title:@"PubCraft Preview"];
    [self.secondaryWindows addObject:window];
    [window makeKeyAndOrderFront:nil];
    return view;
}
- (void)webViewDidClose:(WKWebView *)webView {
    if (webView != self.editor) [webView.window close];
}
- (void)webView:(WKWebView *)webView runJavaScriptAlertPanelWithMessage:(NSString *)message initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(void))completionHandler {
    (void)webView; (void)frame;
    NSAlert *alert = [NSAlert new]; alert.messageText = message ?: @""; [alert addButtonWithTitle:@"OK"]; [alert runModal]; completionHandler();
}
- (void)webView:(WKWebView *)webView runJavaScriptConfirmPanelWithMessage:(NSString *)message initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(BOOL))completionHandler {
    (void)webView; (void)frame;
    NSAlert *alert = [NSAlert new]; alert.messageText = message ?: @""; [alert addButtonWithTitle:@"OK"]; [alert addButtonWithTitle:@"Cancel"]; completionHandler([alert runModal] == NSAlertFirstButtonReturn);
}
- (void)webView:(WKWebView *)webView runJavaScriptTextInputPanelWithPrompt:(NSString *)prompt defaultText:(NSString *)defaultText initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(NSString *))completionHandler {
    (void)webView; (void)frame;
    NSAlert *alert = [NSAlert new]; alert.messageText = prompt ?: @"";
    NSTextField *field = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 320, 24)]; field.stringValue = defaultText ?: @""; alert.accessoryView = field;
    [alert addButtonWithTitle:@"OK"]; [alert addButtonWithTitle:@"Cancel"];
    completionHandler([alert runModal] == NSAlertFirstButtonReturn ? field.stringValue : nil);
}
- (void)webView:(WKWebView *)webView runOpenPanelWithParameters:(WKOpenPanelParameters *)parameters initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(NSArray<NSURL *> *))completionHandler {
    if (webView != self.editor || ![self isEditorURL:webView.URL] || !frame.mainFrame) { completionHandler(nil); return; }
    NSOpenPanel *panel = [NSOpenPanel openPanel];
    panel.allowsMultipleSelection = parameters.allowsMultipleSelection;
    panel.canChooseDirectories = parameters.allowsDirectories;
    panel.canChooseFiles = !parameters.allowsDirectories;
    completionHandler([panel runModal] == NSModalResponseOK ? panel.URLs : nil);
}

#pragma mark Downloads
- (void)download:(WKDownload *)download decideDestinationUsingResponse:(NSURLResponse *)response suggestedFilename:(NSString *)suggestedFilename completionHandler:(void (^)(NSURL *))completionHandler {
    if (![self isLocalURL:response.URL]) { completionHandler(nil); return; }
    NSSavePanel *panel = [NSSavePanel savePanel];
    panel.nameFieldStringValue = suggestedFilename.lastPathComponent.length ? suggestedFilename.lastPathComponent : @"download";
    if ([panel runModal] != NSModalResponseOK || !panel.URL) { completionHandler(nil); return; }
    NSURL *target = panel.URL;
    NSURL *temporary = [[target URLByDeletingLastPathComponent] URLByAppendingPathComponent:[@".pubcraft-download-" stringByAppendingString:NSUUID.UUID.UUIDString]];
    [self.downloads setObject:@{ @"temporary": temporary, @"target": target } forKey:download];
    completionHandler(temporary);
}
- (void)download:(WKDownload *)download willPerformHTTPRedirection:(NSHTTPURLResponse *)response newRequest:(NSURLRequest *)request decisionHandler:(void (^)(WKDownloadRedirectPolicy))decisionHandler {
    (void)download; (void)response;
    decisionHandler([self isLocalURL:request.URL] ? WKDownloadRedirectPolicyAllow : WKDownloadRedirectPolicyCancel);
}
- (void)downloadDidFinish:(WKDownload *)download {
    NSDictionary *entry = [self.downloads objectForKey:download];
    NSURL *temporary = entry[@"temporary"], *target = entry[@"target"];
    if (temporary && target && rename(temporary.fileSystemRepresentation, target.fileSystemRepresentation) != 0) {
        [self showError:@"Could not save download" detail:[NSString stringWithFormat:@"The existing destination was not replaced. Download remains at %@ (%s).", temporary.path, strerror(errno)]];
    }
    [self.downloads removeObjectForKey:download];
}
- (void)download:(WKDownload *)download didFailWithError:(NSError *)error resumeData:(NSData *)resumeData {
    (void)resumeData;
    NSDictionary *entry = [self.downloads objectForKey:download];
    NSURL *temporary = entry[@"temporary"];
    if (temporary) [NSFileManager.defaultManager removeItemAtURL:temporary error:nil];
    [self.downloads removeObjectForKey:download];
    [self showError:@"Download failed" detail:error.localizedDescription];
}
@end

int main(int argc, const char *argv[]) {
    @autoreleasepool {
        NSApplication *application = NSApplication.sharedApplication;
        [application setActivationPolicy:NSApplicationActivationPolicyRegular];
        static PCLauncher *delegate;
        delegate = [PCLauncher new];
        if (argc == 2 && argv[1][0] != '-') delegate.initialPath = [NSString stringWithUTF8String:argv[1]];
        application.delegate = delegate;
        [application run];
        return delegate.exitStatus;
    }
}
