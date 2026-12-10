import assert from "node:assert/strict";
import fs from "node:fs";
import vm from "node:vm";
import ts from "typescript";

function loadModule(path) {
  const source = ts.transpileModule(
    fs.readFileSync(new URL(path, import.meta.url), "utf8"),
    {
      compilerOptions: {
        module: ts.ModuleKind.CommonJS,
        target: ts.ScriptTarget.ES2020,
      },
    },
  ).outputText;
  const module = { exports: {} };
  vm.runInNewContext(source, { module, exports: module.exports });
  return module.exports;
}

const {
  computePageCurl,
  constrainCanonicalTip,
  computeAutoFlipPointer,
  shouldCommitFlip,
  computeSettleDuration,
} = loadModule("../src/lib/reader/pageCurlEngine.ts");

function applyMatrix(m, p) {
  return {
    x: m.a * p.x + m.c * p.y + m.e,
    y: m.b * p.x + m.d * p.y + m.f,
  };
}

function assertFinitePath(cmds, label) {
  for (const cmd of cmds) {
    if (cmd.type === "M" || cmd.type === "L") {
      assert.ok(Number.isFinite(cmd.x) && Number.isFinite(cmd.y), `${label} finite ML`);
    } else if (cmd.type === "Q") {
      assert.ok(
        Number.isFinite(cmd.cx) &&
          Number.isFinite(cmd.cy) &&
          Number.isFinite(cmd.x) &&
          Number.isFinite(cmd.y),
        `${label} finite Q`,
      );
    }
  }
}

// 1. Spine-hinge circle constraints never allow tearing
for (const [rx, ry] of [
  [-999, 600],
  [200, -500],
  [-400, 1200],
  [599, 599],
  [0, 300],
]) {
  const L = 400;
  const H = 600;
  const p = constrainCanonicalTip({ x: rx, y: ry }, L, H);
  assert.ok(Math.hypot(p.x, p.y - H) <= L + 1e-3, `bottom spine disk holds for (${rx},${ry})`);
  assert.ok(Math.hypot(p.x, p.y) <= Math.hypot(L, H) + 1e-3, `top spine disk holds for (${rx},${ry})`);
  assert.ok(p.y <= H, `y stays above bottom edge`);
}

// 2. Reflection matrix maps original corner f EXACTLY to tip a across ALL 4 corners and both layouts
for (const layoutMode of ["single", "double"]) {
  for (const flipEdge of ["right", "left"]) {
    for (const cornerY of ["bottom", "top"]) {
      const W = 900;
      const H = 640;
      for (const t of [0.05, 0.2, 0.45, 0.72, 0.96]) {
        const ptr = computeAutoFlipPointer(t, W, H, flipEdge, cornerY, layoutMode);
        const geom = computePageCurl({
          bookWidth: W,
          bookHeight: H,
          pointer: ptr,
          flipEdge,
          cornerY,
          layoutMode,
        });
        assert.equal(geom.isFlat, false, `active curl at t=${t}`);
        assertFinitePath(geom.regionAPath, `A ${layoutMode}/${flipEdge}/${cornerY}/${t}`);
        assertFinitePath(geom.regionBPath, `B ${layoutMode}/${flipEdge}/${cornerY}/${t}`);
        assertFinitePath(geom.regionCPath, `C ${layoutMode}/${flipEdge}/${cornerY}/${t}`);

        // Reflecting corner f across fold axis MUST land on tip a!
        const reflectedCorner = applyMatrix(geom.reflectionMatrix, geom.corner);
        const err = Math.hypot(
          reflectedCorner.x - geom.tip.x,
          reflectedCorner.y - geom.tip.y,
        );
        assert.ok(
          err < 1.5,
          `reflection exactness (${layoutMode}/${flipEdge}/${cornerY}/t=${t}): err=${err.toFixed(3)}`,
        );
      }
    }
  }
}

// 3. Case 1 (corner curl exiting vertical edge) AND Case 2 (deep/horizontal roll exiting opposite edge)
const case1 = computePageCurl({
  bookWidth: 800,
  bookHeight: 1000,
  pointer: { x: 680, y: 840 },
  flipEdge: "right",
  cornerY: "bottom",
  layoutMode: "single",
});
assert.equal(case1.exitsOppositeEdge, false, "small corner lift exits vertical edge");

const case2 = computePageCurl({
  bookWidth: 800,
  bookHeight: 1000,
  pointer: { x: 200, y: 995 },
  flipEdge: "right",
  cornerY: "bottom",
  layoutMode: "single",
});
assert.equal(case2.exitsOppositeEdge, true, "horizontal drag exits top edge smoothly");
assertFinitePath(case2.regionAPath, "case2 A");
assertFinitePath(case2.regionBPath, "case2 B");
assertFinitePath(case2.regionCPath, "case2 C");

// 4. Double-page spread full completion lands right leaf flat onto left half [0, W/2]
const doubleEnd = computePageCurl({
  bookWidth: 1000,
  bookHeight: 700,
  pointer: { x: 0.5, y: 699 },
  flipEdge: "right",
  cornerY: "bottom",
  layoutMode: "double",
});
assert.ok(doubleEnd.progress > 0.99, `double spread nears 1.0 (${doubleEnd.progress})`);
assert.equal(doubleEnd.spineX, 500);
assert.equal(doubleEnd.leafWidth, 500);

// 5. Commit & flick velocity physics
assert.equal(shouldCommitFlip(0.35, 0, "right"), true);
assert.equal(shouldCommitFlip(0.12, -650, "right"), true, "fast leftward flick commits");
assert.equal(shouldCommitFlip(0.12, 0, "right"), false, "slow short drag cancels");
assert.equal(shouldCommitFlip(0.12, 650, "left"), true, "fast rightward flick commits on left edge");
assert.ok(
  computeSettleDuration(200, 400, 1200) < computeSettleDuration(600, 400, 0),
  "faster/shorter settle takes less time",
);

console.log("test-page-curl.mjs: ALL PASSED");
