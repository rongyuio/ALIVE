//go:build darwin && !ios

package ios

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestExternalDisplaySceneLifecycle verifies that non-application scenes
// (such as .windowExternalDisplayNonInteractive for HDMI/AirPlay output)
// do not block Event.active(false) / Event.background(true), do not emit
// lifecycle events of their own, and are ignored by Host.presenter.
func TestExternalDisplaySceneLifecycle(t *testing.T) {
	sdkOut, err := exec.Command("xcrun", "--sdk", "iphonesimulator", "--show-sdk-path").Output()
	if err != nil {
		t.Skipf("iphonesimulator SDK unavailable: %v", err)
	}
	sdk := strings.TrimSpace(string(sdkOut))

	arch := "arm64"
	if runtime.GOARCH == "amd64" {
		arch = "x86_64"
	}
	target := arch + "-apple-ios17.0-simulator"

	tmp := t.TempDir()
	stubC := filepath.Join(tmp, "stub.c")
	if err := os.WriteFile(stubC, []byte(sceneTestStubC), 0o644); err != nil {
		t.Fatal(err)
	}
	probeSwift := filepath.Join(tmp, "probe.swift")
	if err := os.WriteFile(probeSwift, []byte(sceneTestProbeSwift), 0o644); err != nil {
		t.Fatal(err)
	}

	stubO := filepath.Join(tmp, "stub.o")
	if out, err := exec.Command("xcrun", "--sdk", "iphonesimulator", "clang", "-c",
		"-target", target, "-isysroot", sdk, "-I", ".", stubC, "-o", stubO).CombinedOutput(); err != nil {
		t.Fatalf("clang stub failed: %v\n%s", err, out)
	}

	swiftFiles, err := filepath.Glob(filepath.Join("Sources", "MyGoHost", "*.swift"))
	if err != nil || len(swiftFiles) == 0 {
		t.Fatalf("no Swift host sources found: %v", err)
	}
	bin := filepath.Join(tmp, "scene-probe")
	args := []string{
		"--sdk", "iphonesimulator", "swiftc",
		"-parse-as-library", "-module-name", "MyGoHost",
		"-target", target, "-sdk", sdk,
		"-import-objc-header", "MyGo.h",
		stubO,
		"-Xlinker", "-e", "-Xlinker", "_probe_main",
		"-o", bin,
	}
	args = append(args, swiftFiles...)
	args = append(args, probeSwift)
	if out, err := exec.Command("xcrun", args...).CombinedOutput(); err != nil {
		t.Fatalf("swiftc failed: %v\n%s", err, out)
	}

	udid := bootedSimulatorUDID()
	if udid == "" {
		t.Skip("compiled iOS host test binary, skipping execution (no booted iOS simulator)")
	}
	out, err := exec.Command("xcrun", "simctl", "spawn", udid, bin).CombinedOutput()
	if err != nil {
		t.Fatalf("simulator scene lifecycle test failed: %v\n%s", err, out)
	}
}

func bootedSimulatorUDID() string {
	if id := os.Getenv("SIMULATOR"); id != "" {
		return id
	}
	out, err := exec.Command("xcrun", "simctl", "list", "devices", "booted").Output()
	if err != nil {
		return ""
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if !strings.Contains(line, "(Booted)") {
			continue
		}
		// Lines look like: "    iPhone 17 Pro (CA4DC50B-...) (Booted)"
		open := strings.IndexByte(line, '(')
		if open < 0 {
			continue
		}
		close := strings.IndexByte(line[open+1:], ')')
		if close <= 0 {
			continue
		}
		return line[open+1 : open+1+close]
	}
	return ""
}

const sceneTestStubC = `
#include <stdint.h>
#include <stddef.h>
#include <stdlib.h>
#include "MyGo.h"

extern void run_probe(void);
extern void probe_record_event(const uint8_t *msg, size_t len);

void mygo_start(mygo_host *host) { (void)host; }
void mygo_drain(void) {}
void mygo_free(uint8_t *p) { free(p); }
void mygo_event(uint8_t *msg, size_t len, int on_main, uint8_t **reply, size_t *reply_len) {
    (void)on_main;
    probe_record_event(msg, len);
    if (reply) *reply = NULL;
    if (reply_len) *reply_len = 0;
}

int probe_main(int argc, char **argv) {
    (void)argc;
    (void)argv;
    run_probe();
    return 0;
}
`

const sceneTestProbeSwift = `
import UIKit
import ObjectiveC

private var recordedEvents: [[UInt8]] = []

@_cdecl("probe_record_event")
func probeRecordEvent(_ ptr: UnsafePointer<UInt8>?, _ len: Int) {
    guard let ptr, len > 0 else { return }
    recordedEvents.append(Array(UnsafeBufferPointer(start: ptr, count: len)))
}

private final class FakeApp: NSObject {
    @objc var connectedScenes: Set<UIScene> = []
    @objc var supportsMultipleScenes: Bool = false
}

private let fakeApp = FakeApp()

private func installAppSwizzle() {
    let cls: AnyClass = UIApplication.self
    let orig = class_getClassMethod(cls, #selector(getter: UIApplication.shared))!
    let block: @convention(block) (AnyObject) -> AnyObject = { _ in fakeApp }
    method_setImplementation(orig, imp_implementationWithBlock(block))
}

private var roleAssocKey: UInt8 = 0
private var sessionAssocKey: UInt8 = 0
private var stateAssocKey: UInt8 = 0
private var keyWinAssocKey: UInt8 = 0

private let fakeSessionClass: AnyClass = {
    let c: AnyClass = objc_allocateClassPair(UISceneSession.self, "MyGoTestSceneSession", 0)!
    let roleBlock: @convention(block) (AnyObject) -> NSString = { obj in
        (objc_getAssociatedObject(obj, &roleAssocKey) as? NSString) ?? (UISceneSession.Role.windowApplication.rawValue as NSString)
    }
    class_addMethod(c, #selector(getter: UISceneSession.role), imp_implementationWithBlock(roleBlock), "@@:")
    objc_registerClassPair(c)
    return c
}()

private let fakeWindowSceneClass: AnyClass = {
    let c: AnyClass = objc_allocateClassPair(UIWindowScene.self, "MyGoTestWindowScene", 0)!
    let sessBlock: @convention(block) (AnyObject) -> AnyObject = { obj in
        objc_getAssociatedObject(obj, &sessionAssocKey)! as AnyObject
    }
    let stateBlock: @convention(block) (AnyObject) -> Int = { obj in
        (objc_getAssociatedObject(obj, &stateAssocKey) as? Int) ?? UIScene.ActivationState.unattached.rawValue
    }
    let keyWinBlock: @convention(block) (AnyObject) -> AnyObject? = { obj in
        objc_getAssociatedObject(obj, &keyWinAssocKey) as AnyObject?
    }
    class_addMethod(c, #selector(getter: UIScene.session), imp_implementationWithBlock(sessBlock), "@@:")
    class_addMethod(c, #selector(getter: UIScene.activationState), imp_implementationWithBlock(stateBlock), "q@:")
    class_addMethod(c, #selector(getter: UIWindowScene.keyWindow), imp_implementationWithBlock(keyWinBlock), "@@:")
    objc_registerClassPair(c)
    return c
}()

private final class FakeWindow: NSObject {
    @objc var rootViewController: UIViewController?
    init(root: UIViewController) { self.rootViewController = root }
}

private func makeScene(role: UISceneSession.Role, state: UIScene.ActivationState, keyWindow: AnyObject? = nil) -> UIWindowScene {
    let sess = class_createInstance(fakeSessionClass, 0)! as! UISceneSession
    objc_setAssociatedObject(sess, &roleAssocKey, role.rawValue as NSString, .OBJC_ASSOCIATION_RETAIN_NONATOMIC)
    let scene = class_createInstance(fakeWindowSceneClass, 0)! as! UIWindowScene
    objc_setAssociatedObject(scene, &sessionAssocKey, sess, .OBJC_ASSOCIATION_RETAIN_NONATOMIC)
    objc_setAssociatedObject(scene, &stateAssocKey, state.rawValue, .OBJC_ASSOCIATION_RETAIN_NONATOMIC)
    if let kw = keyWindow {
        objc_setAssociatedObject(scene, &keyWinAssocKey, kw, .OBJC_ASSOCIATION_RETAIN_NONATOMIC)
    }
    return scene
}

@_cdecl("run_probe")
func runProbe() {
    installAppSwizzle()
    let delegate = SceneDelegate()
    var failures = 0

    func check(_ name: String, _ ok: Bool, _ detail: String = "") {
        if !ok {
            print("FAIL: \(name) \(detail)")
            failures += 1
        }
    }

    let wantActiveFalse = Event.active(active: false)
    let wantBackgroundTrue = Event.background(background: true)

    // 1. App scene resigns active while external display scene is foregroundActive.
    do {
        let app = makeScene(role: .windowApplication, state: .foregroundInactive)
        let ext = makeScene(role: .windowExternalDisplayNonInteractive, state: .foregroundActive)
        fakeApp.connectedScenes = [app, ext]
        recordedEvents.removeAll()
        delegate.sceneWillResignActive(app)
        check("resignActive with foregroundActive external display",
              recordedEvents == [wantActiveFalse], "got \(recordedEvents)")
    }

    // 2. App scene enters background while external display scene is foregroundActive.
    do {
        let app = makeScene(role: .windowApplication, state: .background)
        let ext = makeScene(role: .windowExternalDisplayNonInteractive, state: .foregroundActive)
        fakeApp.connectedScenes = [app, ext]
        recordedEvents.removeAll()
        delegate.sceneDidEnterBackground(app)
        check("enterBackground with foregroundActive external display",
              recordedEvents == [wantBackgroundTrue], "got \(recordedEvents)")
    }

    // 3. App scene enters background while external display scene is foregroundInactive.
    do {
        let app = makeScene(role: .windowApplication, state: .background)
        let ext = makeScene(role: .windowExternalDisplayNonInteractive, state: .foregroundInactive)
        fakeApp.connectedScenes = [app, ext]
        recordedEvents.removeAll()
        delegate.sceneDidEnterBackground(app)
        check("enterBackground with foregroundInactive external display",
              recordedEvents == [wantBackgroundTrue], "got \(recordedEvents)")
    }

    // 4. Two application scenes: second is still foregroundActive.
    do {
        let app1 = makeScene(role: .windowApplication, state: .foregroundInactive)
        let app2 = makeScene(role: .windowApplication, state: .foregroundActive)
        fakeApp.connectedScenes = [app1, app2]
        recordedEvents.removeAll()
        delegate.sceneWillResignActive(app1)
        check("resignActive with another active app scene", recordedEvents.isEmpty, "got \(recordedEvents)")
        delegate.sceneDidEnterBackground(app1)
        check("enterBackground with another active app scene", recordedEvents.isEmpty, "got \(recordedEvents)")
    }

    // 5. Two application scenes: second is foregroundInactive.
    do {
        let app1 = makeScene(role: .windowApplication, state: .background)
        let app2 = makeScene(role: .windowApplication, state: .foregroundInactive)
        fakeApp.connectedScenes = [app1, app2]
        recordedEvents.removeAll()
        delegate.sceneWillResignActive(app1)
        check("resignActive with another inactive app scene",
              recordedEvents == [wantActiveFalse], "got \(recordedEvents)")
        recordedEvents.removeAll()
        delegate.sceneDidEnterBackground(app1)
        check("enterBackground with another inactive app scene", recordedEvents.isEmpty, "got \(recordedEvents)")
    }

    // 6. Non-application scene hitting SceneDelegate callbacks emits nothing.
    do {
        let ext = makeScene(role: .windowExternalDisplayNonInteractive, state: .background)
        fakeApp.connectedScenes = [ext]
        recordedEvents.removeAll()
        delegate.sceneDidBecomeActive(ext)
        delegate.sceneWillResignActive(ext)
        delegate.sceneDidEnterBackground(ext)
        delegate.sceneWillEnterForeground(ext)
        check("external display scene lifecycle callbacks emit nothing",
              recordedEvents.isEmpty, "got \(recordedEvents)")
    }

    // 7. Host.presenter ignores active non-application scenes.
    do {
        let extVC = UIViewController()
        let extWin = FakeWindow(root: extVC)
        let ext = makeScene(role: .windowExternalDisplayNonInteractive, state: .foregroundActive, keyWindow: extWin)
        fakeApp.connectedScenes = [ext]
        let got = Host.shared.presenter
        check("Host.presenter ignores active external display scene",
              got === Host.shared.root, "got \(got) instead of Host.shared.root")

        let appVC = UIViewController()
        let appWin = FakeWindow(root: appVC)
        let app = makeScene(role: .windowApplication, state: .foregroundActive, keyWindow: appWin)
        fakeApp.connectedScenes = [ext, app]
        let gotWithApp = Host.shared.presenter
        check("Host.presenter picks active application scene over external display scene",
              gotWithApp === appVC, "got \(gotWithApp) instead of appVC")
    }

    exit(failures == 0 ? 0 : 1)
}
`
