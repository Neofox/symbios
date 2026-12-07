// Public surface of the 0B renderer for the observer UI (Wave 1E). Mount an
// IslandScene on a canvas, feed it a StreamDriver (WebSocket transport in 1D,
// ReplayTransport for fixtures), and read camera/selection state from it.
export { IslandScene, type IslandSceneOptions, type Quality } from "./render/island-scene.ts";
export { BOOKMARKS, CameraRig, type CameraView } from "./render/camera.ts";
export type { MetricsSnapshot } from "./render/metrics.ts";
export { StreamDriver, type ConnectionInfo, type ConnectionPhase, type StreamListener, type StreamTransport } from "./stream/driver.ts";
export { ReplayTransport, type ReplayOptions } from "./stream/replay.ts";
export { WorldStore } from "./stream/world-store.ts";
export { PoseInterpolator, type VisualPose } from "./stream/interpolation.ts";
export { DayStream, DAY_SECONDS } from "./fixtures/day-stream.ts";
export { validateTerrain, type TerrainData } from "./terrain/terrain-data.ts";
