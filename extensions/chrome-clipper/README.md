# Axoloom Web Clipper (Manifest V3)

Local-first browser extension for **Chrome, Brave, Arc, and Edge** that clips web articles, technical documentation, and highlighted text directly into your local **Axoloom** vault (`http://127.0.0.1:7470`) with zero external servers or telemetry.

## Features
- **Full Article & Selection Modes:** Captures rendered DOM content from the active tab (including authenticated pages) or clips highlighted text via popup or right-click context menu.
- **Immediate Brain Indexing:** Automatically writes clean Markdown with YAML frontmatter (`title`, `project`, `source_url`, `clipped_at`) and indexes it into SQLite FTS5 and the Axoloom connectome.

## Installation (Load Unpacked)
1. Ensure `axoloom serve` is running locally (`http://127.0.0.1:7470`).
2. Open `chrome://extensions` (or `brave://extensions` / `arc://extensions`).
3. Enable **Developer mode** in the top-right corner.
4. Click **Load unpacked** and select this `extensions/chrome-clipper` directory.
