import { expect, it } from "vitest";
import { shapeGrid } from "../render/works.ts";
import { countExposedFaces } from "../voxel/mesher.ts";
import { caption, facesSeen } from "./work-view.ts";

it("says what it is and who made it", () => {
  expect(caption({ title: "The sea", picture: ["b"] }, "Pip")).toEqual({ title: "The sea", by: "A picture by Pip" });
  expect(caption({ words: "Hello" }, "Pip")).toEqual({ title: "A sign", by: "by Pip" });
  expect(caption({ shape: [["r"]] }, "the creature")).toEqual({ title: "A carving", by: "by the creature" });
});

it("shows three sides of a carving at every turn, and nothing that another cell hides", () => {
  const cube = shapeGrid(Array.from({ length: 3 }, () => Array<string>(3).fill("sss")));
  for (const yaw of [-2.4, -0.6, 0.3, 1.2, 2.9]) {
    const faces = facesSeen(cube, yaw);
    expect(faces).toHaveLength(countExposedFaces(cube) / 2);
    expect(faces.filter((f) => f.side === "y")).toHaveLength(9);
  }
});

it("draws the far cells first, so that the near ones cover them", () => {
  const grid = shapeGrid([["rr", "rr"], ["r.", ".r"]]);
  for (const yaw of [-2.4, -0.6, 0.3, 1.2, 2.9]) {
    // On the shape's own axes, toward the eye.
    const ex = -Math.sin(yaw), ez = Math.cos(yaw);
    const cells = facesSeen(grid, yaw).map(({ corners, side }) => {
      const [x, y, z] = [0, 1, 2].map((i) => corners.reduce((sum, c) => sum + c[i as 0 | 1 | 2], 0) / 4) as [number, number, number];
      // From the middle of a face to the middle of its cell.
      return { x: side === "x" ? x - Math.sign(ex) / 2 : x, y: side === "y" ? y - 0.5 : y, z: side === "z" ? z - Math.sign(ez) / 2 : z };
    });
    cells.forEach((far, i) => cells.slice(i + 1).forEach((near) => {
      const behind = (near.x - far.x) * Math.sign(ex) <= 0 && near.y <= far.y && (near.z - far.z) * Math.sign(ez) <= 0;
      expect(behind && (near.x !== far.x || near.y !== far.y || near.z !== far.z), `yaw ${yaw}`).toBe(false);
    }));
  }
});
