// runtime.js — saving runtime settings piecewise. Shared by the settings page
// and the setup wizard (location step). Analysis values go through their own
// endpoint (saveAnalysisPatch), which the protection level can open to
// visitors (F-72); the rest needs full access.

import { api } from "./api.js";
import { withLogin } from "./auth.js";

// saveRuntimePatch saves some runtime fields. The endpoint needs the complete
// set, so it re-reads the current state first and only overrides `patch`:
// one form never resets what another form (or another device) changed.
export function saveRuntimePatch(patch) {
  return withLogin(async () => {
    const rt = (await api.state()).config.runtime;
    return api.saveRuntime({
      recordSeconds: rt.recordSeconds,
      pauseSeconds: rt.pauseSeconds,
      confidenceThreshold: rt.confidenceThreshold,
      retainAudio: rt.retainAudio,
      audioRetentionDays: rt.audioRetentionDays,
      audioMaxClips: rt.audioMaxClips,
      audioCleanupStrategy: rt.audioCleanupStrategy,
      overlapSeconds: rt.overlapSeconds,
      location: rt.location,
      ...patch,
    });
  });
}

// saveAnalysisPatch saves analysis values only (animal groups, confidence,
// recording/pause, overlap, repeat cooldown, range filter); omitted fields
// keep their value, so no state read is needed.
export function saveAnalysisPatch(patch) {
  return withLogin(() => api.saveAnalysis(patch));
}
