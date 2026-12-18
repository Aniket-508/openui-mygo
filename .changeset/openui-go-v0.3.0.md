---
default: patch
---

# Built on openui-go v0.3.0

The language core now bounds evaluation on any input, streams long replies
in close to linear time, and hands out copies of state and events, so a
hostile or very long model reply can no longer stall the app.
