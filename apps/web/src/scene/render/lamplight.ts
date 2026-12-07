import { MathUtils, PointLight, type Object3D } from "three";

interface LightHint {
  color: string;
  intensity: number;
  distance: number;
}

export function addAuthoredLight(anchor: Object3D, hint: LightHint) {
  const light = new PointLight(hint.color, 0, hint.distance, 1.6);
  light.name = anchor.name + "_point";
  light.visible = false;
  anchor.add(light);
  return { light, base: hint.intensity };
}

export function setLampStrength(lamp: ReturnType<typeof addAuthoredLight>, strength: number): void {
  lamp.light.intensity = lamp.base * strength;
  lamp.light.visible = lamp.light.intensity > 0.001;
}

/** Kept separate from the night sky so the lamps come on during twilight. */
export function lampStrength(sunElevation: number): number {
  return 1 - MathUtils.smoothstep(sunElevation, -0.065, 0.22);
}

export function lightStaticProps(props: Object3D) {
  const anchors: { node: Object3D; hint: LightHint }[] = [];
  props.traverse(node => {
    const hint = node.userData.symbios?.light as LightHint | undefined;
    if (hint) anchors.push({ node, hint });
  });
  return anchors.map(({ node, hint }) => addAuthoredLight(node, hint));
}
