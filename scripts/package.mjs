// Packs bin/scrcpy-panel.exe into bin/release, together with the licences of
// everything compiled into it, and writes a checksum.
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { copyFileSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { findZig } from "./zig.mjs";

const root = join(import.meta.dirname, "..");
const release = join(root, "bin", "release");
const stage = join(root, "bin", "stage");
const archive = "scrcpy-panel-windows-amd64.zip";
const lines = (s) => s.split(/\r?\n/).filter(Boolean);

function licenceText(dir) {
  const file = readdirSync(dir).find((f) => /^(licen[cs]e|copying)/i.test(f));
  return file ? readFileSync(join(dir, file), "utf8").trim() : "";
}

function goModules() {
  const format = "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}\t{{.Dir}}{{end}}{{end}}";
  const out = execFileSync("go", ["list", "-deps", "-tags", "production", "-f", format, "."], {
    cwd: root, encoding: "utf8", env: { ...process.env, GOOS: "windows", CGO_ENABLED: "0" },
  });
  const goroot = execFileSync("go", ["env", "GOROOT"], { encoding: "utf8" }).trim();
  return [["Go", goroot], ...new Set(lines(out))].map((l) => (Array.isArray(l) ? l : l.split("\t")));
}

function npmPackages() {
  const frontend = join(root, "frontend");
  const { packages } = JSON.parse(readFileSync(join(frontend, "package-lock.json"), "utf8"));
  return Object.entries(packages)
    .filter(([path, p]) => path && !p.dev && existsSync(join(frontend, path)))
    .map(([path, p]) => [`${path.split("node_modules/").pop()} ${p.version}`, join(frontend, path), p.license]);
}

// The parts of the C runtime that end up in the webcam component.
function nativeLibraries() {
  const { lib } = findZig();
  return [["Zig compiler-rt", dirname(lib)], ["mingw-w64 runtime", join(lib, "libc", "mingw")]];
}

// Many packages share the same text, so list them together.
const byText = new Map();
for (const [name, dir, declared] of [...goModules(), ...nativeLibraries(), ...npmPackages()]) {
  const text = licenceText(dir) || (declared ? `Declared licence: ${declared}` : "");
  if (!text) throw new Error(`no licence found for ${name}`);
  byText.set(text, [...(byText.get(text) ?? []), name]);
}
const notices = [...byText].map(([text, names]) => `${names.join("\n")}\n\n${text}\n`).join(`\n${"-".repeat(78)}\n\n`);

rmSync(release, { recursive: true, force: true });
rmSync(stage, { recursive: true, force: true });
mkdirSync(release, { recursive: true });
mkdirSync(stage);
copyFileSync(join(root, "bin", "scrcpy-panel.exe"), join(stage, "scrcpy-panel.exe"));
copyFileSync(join(root, "LICENSE"), join(stage, "LICENSE.txt"));
writeFileSync(join(stage, "THIRD-PARTY-LICENSES.txt"), notices);
const tar = process.platform === "win32" ? join(process.env.SystemRoot, "System32", "tar.exe") : "tar";
execFileSync(tar, ["-a", "-c", "-f", join(release, archive), "-C", stage, ...readdirSync(stage)]);
rmSync(stage, { recursive: true });

const hash = createHash("sha256").update(readFileSync(join(release, archive))).digest("hex");
writeFileSync(join(release, "SHA256SUMS.txt"), `${hash}  ${archive}\n`);
console.log(`${archive}: ${byText.size} distinct licence texts, sha256 ${hash}`);
