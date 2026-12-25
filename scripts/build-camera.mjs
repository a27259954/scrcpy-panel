// Builds the webcam component into internal/webcam/dist, from where it is
// embedded into the executable.
import { spawnSync } from "node:child_process";
import { copyFileSync, globSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { findZig } from "./zig.mjs";

const root = join(import.meta.dirname, "..");
const source = join(root, "internal", "webcam", "native");
const name = "scrcpy-panel-camera.dll";

const out = mkdtempSync(join(tmpdir(), "scrcpy-panel-"));
try {
  const { path: zig } = findZig();
  const args = [
    "cc", "-target", "x86_64-windows.win10-gnu", "-shared", "-std=c++20", "-O2", "-s",
    // No C++ runtime: Windows loads this into a service.
    "-nostdlib++", "-nostdinc++", "-fno-exceptions", "-fno-rtti", "-fms-extensions",
    "-Wall", "-Wextra", "-Werror", "-Wno-dll-attribute-on-redeclaration",
    ...globSync("*.cpp", { cwd: source }).sort(),
    "-o", join(out, name), "-lmfplat", "-lmfuuid", "-lole32",
  ];
  // Zig sometimes trips over itself while it builds its own libraries for the
  // first time. What it finished is cached, so another run gets further.
  for (let attempt = 1; ; attempt++) {
    const { status, stderr } = spawnSync(zig, args, { cwd: source, encoding: "utf8", stdio: ["ignore", "inherit", "pipe"] });
    if (status === 0) break;
    if (attempt === 5 || !stderr?.includes("sub-compilation of")) {
      console.error(stderr);
      process.exitCode = 1;
      break;
    }
  }
  if (!process.exitCode) copyFileSync(join(out, name), join(root, "internal", "webcam", "dist", name));
} finally {
  rmSync(out, { recursive: true, force: true });
}
