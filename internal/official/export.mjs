// Writes the LibrarySpec of the official @openuidev/react-ui library, the
// ground truth for the names and positional signatures of the built-in
// components. TestOfficialABI checks the catalog against the output.
//
// package.json pins the exact versions. Regenerate in a scratch directory so
// node_modules never lands in the repository:
//
//	dir=$(mktemp -d)
//	cp internal/official/package.json internal/official/export.mjs "$dir"
//	(cd "$dir" && npm install --no-audit --no-fund --ignore-scripts && node export.mjs) > testdata/official-library.json
//
// FollowUpBlock and FollowUpItem exist only in the chat library, so its
// components that the main library lacks are added after the main library's.
import { readFileSync } from 'node:fs';
import { openuiChatLibrary, openuiLibrary } from '@openuidev/react-ui/genui-lib';

const spec = openuiLibrary.toSpec();
const chat = openuiChatLibrary.toSpec();
for (const [name, component] of Object.entries(chat.components)) {
  if (spec.components[name]) continue;
  spec.components[name] = component;
  spec.schema.properties[name] = chat.schema.properties[name];
  spec.schema.$defs[name] = chat.schema.$defs[name];
}
// The id records which release the file was made from.
const { dependencies } = JSON.parse(readFileSync(new URL('package.json', import.meta.url), 'utf8'));
spec.id = `@openuidev/react-ui@${dependencies['@openuidev/react-ui']}`;
process.stdout.write(JSON.stringify(spec, null, 2) + '\n');
