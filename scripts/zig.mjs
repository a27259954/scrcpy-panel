// Zig is used as a C++ compiler because it is a single download that builds the
// same file everywhere.
import { execFileSync } from "node:child_process";
import { globSync } from "node:fs";
import { join } from "node:path";

/** Returns the path of Zig, and of the libraries that come with it. */
export function findZig() {
  // winget only updates PATH for new terminals.
  const winget = join(process.env.LOCALAPPDATA ?? "", "Microsoft", "WinGet", "Packages", "zig.zig_*", "zig-*", "zig.exe");
  for (const path of [process.env.ZIG, "zig", ...globSync(winget.replaceAll("\\", "/"))].filter(Boolean)) {
    try {
      const env = execFileSync(path, ["env"], { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] });
      return { path, lib: JSON.parse(env.match(/\blib_dir"?\s*[=:]\s*("(?:[^"\\]|\\.)*")/)[1]) };
    } catch { /* try the next */ }
  }
  console.error("Zig is needed to build the webcam component: winget install --id zig.zig -e");
  process.exit(1);
}
