import assert from "node:assert/strict";
import { resolveBuildApiUrl } from "./api-target.mjs";
const remote = "https://release.invalid/api/v1";
assert.equal(resolveBuildApiUrl("serve", "1", remote), "/api/v1");
assert.equal(resolveBuildApiUrl("build", undefined, remote), "/api/v1");
assert.equal(resolveBuildApiUrl("build", "1", remote), remote);
for (const bad of [undefined, "/api/v1", "http://release.invalid/api/v1", `${remote}?q=1`, "https://u:p@release.invalid/api/v1"]) {
  assert.throws(() => resolveBuildApiUrl("build", "1", bad), /NEXT_PUBLIC_API_URL/);
}
