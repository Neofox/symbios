import type { BlockPos } from "@symbios/contracts";
import { type Intersection, Mesh, type Raycaster, Vector3 } from "three";
import type { IslandScene } from "./island-scene.ts";
import { pickScenery } from "./props.ts";

/** A ray exactly on the outside edge can round into the adjacent cell. Bias it a hair into
 * the hit triangle before converting to a cell. Terrain and water both draw merged faces. */
export function onFace({ point, object, face }: Intersection): Vector3 {
  if (!face || !(object instanceof Mesh)) return point;
  const positions = object.geometry.getAttribute("position");
  const centre = new Vector3().fromBufferAttribute(positions, face.a);
  const v = new Vector3();
  centre.add(v.fromBufferAttribute(positions, face.b)).add(v.fromBufferAttribute(positions, face.c));
  return point.clone().lerp(centre.multiplyScalar(1 / 3).applyMatrix4(object.matrixWorld), 1e-7);
}

/** The nearest opaque terrain face (after cutaway) caps every other pick. */
export function pickVisible(ray: Raycaster, block: Intersection | undefined,
  scene: Pick<IslandScene, "ground" | "water" | "entities" | "props" | "vegetation">): string | BlockPos | undefined {
  const water = scene.water?.pick(ray, block?.distance);
  const limit = water?.distance ?? block?.distance;
  const entity = scene.entities.pickHit(ray, limit);
  const scenery = pickScenery(ray, [scene.props?.group, scene.vegetation?.group], entity?.distance ?? limit);
  if (scenery) return scenery;
  // A pond's lily pads sit just over its water. Its bank stones can also stand over dry ground.
  if (entity?.waterBodyId && typeof water?.target === "object" &&
      scene.ground?.waterAtCell(water.target)?.id === entity.waterBodyId) return water.target;
  return entity?.id ?? water?.target
    ?? (block?.face ? scene.ground?.solidAtFace(onFace(block), block.face.normal) : undefined);
}
