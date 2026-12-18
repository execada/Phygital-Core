import { execFileSync } from "node:child_process";
import { openSync, readSync, closeSync } from "node:fs";

const files = execFileSync("git", ["ls-files", "-z"], { encoding: "utf8" }).split("\0");
for (const file of files.filter(Boolean)) {
  const name = file.split("/").at(-1);
  const forbidden = /\.(dump|sql\.gz|pgdump)$/i.test(name)
    || (/^\.env($|\.)/.test(name) && name !== ".env.example");
  const prefix = Buffer.alloc(5);
  const fd = openSync(file, "r");
  try { readSync(fd, prefix, 0, prefix.length, 0); } finally { closeSync(fd); }
  if (forbidden || prefix.toString("ascii") === "PGDMP") {
    console.error("Remove private files from the index:", JSON.stringify(file));
    process.exitCode = 1;
  }
}
