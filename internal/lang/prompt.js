import { readFileSync } from 'node:fs';
import { generateSystemPrompt } from '@openuidev/lang-core';
import { spec } from './catalog.js';

const examples = ['signup', 'insights', 'tickets'].map(name => {
  const source = readFileSync(new URL(`../../examples/${name}.oui`, import.meta.url), 'utf8');
  return `\`\`\`openui-lang\n${source.trimEnd()}\n\`\`\``;
});
const prompt = generateSystemPrompt({
  library: spec,
  promptOptions: {
    examples, bindings: true, builtinFunctions: true, toolCalls: false,
    additionalRules: [
      'Use only these components. TextContent shows plain text, not markup.',
      'Use unique form names and unique field names within each scope.',
      'Use type "submit" to validate a form and "button" to bypass validation.',
    ],
  },
});
console.log(prompt.replace(
  'Buttons without an action automatically send their label to the assistant (equivalent to @ToAssistant(label)).',
  'Always supply an explicit action. Buttons without an action are disabled.',
));
