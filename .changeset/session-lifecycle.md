---
default: major
---

# Safer interactions, batched streaming and image controls

`Session.PushBatch` applies several deltas at once. `Session.Err` explains a rejected operation. A rejected edit keeps the current reply and pending calls. Invalid tool results finish as failures rather than leaving actions waiting. Check for an empty `StoredMessage` before overwriting history: messages over 4 MiB cannot be saved.

Images and thumbnails wait for a finished response and respect `Session.SetImagePolicy`. Large replies share a limit of 4096 tags, table cells and chart values. Tables format visible cells only and charts reuse prepared data between frames.

Custom libraries now take ownership of their definitions and include defaults in their version. Saved replies from earlier custom library versions must be regenerated. The built-in library version is unchanged.
