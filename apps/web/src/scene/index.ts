// Public surface of the 0B renderer for the observer UI (Wave 1E). Mount an
// IslandScene on a canvas, `init` it, then attach a StreamDriver and the
// BlockSync that follows it (liveSession over HTTP, replaySession for
// recordings), and read camera/selection state from it.
export { IslandScene, type IslandSceneOptions, type Quality } from "./render/island-scene.ts";
export { BOOKMARKS, CameraRig, type CameraView } from "./render/camera.ts";
export type { MetricsSnapshot } from "./render/metrics.ts";
export { StreamDriver, type ConnectionInfo, type ConnectionPhase, type StreamListener, type StreamTransport } from "./stream/driver.ts";
export { ReplayTransport, type ReplayOptions } from "./stream/replay.ts";
export { WorldStore } from "./stream/world-store.ts";
export { PoseInterpolator, type VisualPose } from "./stream/interpolation.ts";
export { DayStream, DAY_SECONDS } from "./fixtures/day-stream.ts";
export { BlockSync, type BlockPublication, type BlockSource, type BlockSyncStatus } from "./blocks/sync.ts";
export { Ground } from "./blocks/ground.ts";
export { validateBlockAssets } from "./render/block-assets.ts";
export { liveSession, streamUrl, WsTransport, type LiveSession, type LiveSessionOptions, type WebSocketLike, type WsStatus, type WsTransportOptions } from "./stream/ws.ts";
export { replaySession, REPLAY_STREAMS, type ReplaySession } from "./fixtures/replay-session.ts";
export { fetchRecordedWorld, RECORDED_WORLD_PATH, RecordedBlocks } from "./fixtures/recorded-blocks.ts";
