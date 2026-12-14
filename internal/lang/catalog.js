import { markReactive } from '@openuidev/lang-core';

// Property insertion order is OpenUI's positional ABI. Reuse these descriptors
// for schema validation, native child slots and model-facing signatures.
const string = { type: 'string' }, number = { type: 'number' }, boolean = { type: 'boolean' };
const ref = name => ({ $ref: `#/$defs/${name}` });
const list = items => ({ type: 'array', items });
const oneOf = (...names) => ({ anyOf: names.map(ref) });
const choice = (...values) => ({ type: 'string', enum: values, default: values[0] });
const size = choice('medium', 'small', 'large');
const value = { type: 'string' };
markReactive(value);
const rules = { type: 'object', properties: {
  required: boolean, email: boolean, url: boolean, numeric: boolean,
  min: number, max: number, minLength: number, maxLength: number, pattern: string,
} };
export const content = oneOf('Stack', 'Card', 'TextContent', 'Form', 'FormControl', 'Input',
  'Buttons', 'Button', 'Select', 'Tabs', 'Table', 'BarChart');
const children = list(content);
const layout = {
  direction: choice('column', 'row'), gap: choice('m', 'none', 's', 'l'),
  align: choice('stretch', 'start', 'center', 'end'), justify: choice('start', 'center', 'end', 'between'),
  wrap: { ...boolean, default: false },
};

export const spec = {
  id: 'openui-mygo', version: '0.1.0', root: 'Stack',
  schema: { type: 'object', properties: {}, $defs: {}, functions: {}, actions: {} },
  components: {}, functions: {}, actions: {},
};
export const library = { components: Object.create(null) };
function signature(s) {
  if (s === value) return '$binding<string>';
  if (s.$ref) return s.$ref.slice(8);
  if (s.enum) return s.enum.map(x => JSON.stringify(x)).join(' | ');
  if (s.anyOf) return s.anyOf.map(signature).join(' | ');
  if (s.items) return (s.items.anyOf ? `(${signature(s.items)})` : signature(s.items)) + '[]';
  if (s.properties) return `{ ${params(s)} }`;
  return s.type;
}
function params(s) {
  return Object.entries(s.properties).map(([name, prop]) =>
    `${name}${s.required?.includes(name) ? '' : '?'}: ${signature(prop)}`).join(', ');
}
function component(name, description, required, optional = {}) {
  const properties = { ...required, ...optional };
  const def = { type: 'object', properties, required: Object.keys(required), description };
  spec.schema.properties[name] = ref(name);
  spec.schema.$defs[name] = def;
  spec.components[name] = { description, signature: `${name}(${params(def)})` };
  library.components[name] = { props: { shape: properties } };
}

component('Stack', 'Page root or nested layout; defaults to a column.', { children }, layout);
component('Card', 'Group related content. Use clear for an unframed group.', { children }, {
  variant: choice('card', 'clear'), ...layout,
});
component('TextContent', 'Plain text. Use large-heavy for a title.', { text: string }, {
  size: choice('default', 'small', 'large', 'small-heavy', 'large-heavy'),
});
component('Form', 'Unique form name. Fields appear before the buttons.', {
  name: string, buttons: ref('Buttons'),
}, { fields: list(ref('FormControl')) });
component('FormControl', 'Label a field and optionally show help.', {
  label: string, input: oneOf('Input', 'Select'),
}, { hint: string });
component('Input', 'Single-line field. Use email: true in rules for validation.', { name: string }, {
  placeholder: string, type: choice('text', 'email'), rules, value,
});
component('Buttons', 'Ordered button group.', { buttons: list(ref('Button')) }, { direction: choice('row', 'column') });
component('Button', 'Always give an action. Only the first form button defaults to submit.', { label: string }, {
  action: ref('ActionExpression'), variant: choice('primary', 'secondary'),
  type: { type: 'string', enum: ['submit', 'button'] }, size,
});
component('Select', 'One choice. Bind the value, not the display label.', {
  name: string, items: list(ref('SelectItem')),
}, { placeholder: string, rules, value, size });
component('SelectItem', 'Unique option value and display label.', { value: string, label: string });
component('Tabs', 'Show one panel at a time. The first is initially selected.', { items: list(ref('TabItem')) });
component('TabItem', 'Stable value, tab label and panel.', { value: string, trigger: string, content: children });
component('Table', 'Compare rows using equal-length columns.', { columns: list(ref('Col')) });
component('Col', 'One cell per row.', { label: string, data: list({ anyOf: [string, number] }) }, {
  type: { type: 'string', enum: ['string', 'number'] },
});
component('BarChart', 'Compare categories. Height in pixels.', {
  labels: list(string), series: list(ref('Series')),
}, { variant: choice('vertical', 'horizontal'), xLabel: string, yLabel: string, height: number });
component('Series', 'One finite number per chart label.', { category: string, values: list(number) });
spec.schema.$defs.ActionExpression = { anyOf: [
  { type: 'object', properties: { type: { const: 'open_url' }, url: string }, required: ['type', 'url'] },
  { type: 'object', properties: { type: { const: 'continue_conversation' }, context: {} }, required: ['type'] },
  { type: 'object', properties: { type: string, params: { type: 'object' } }, required: ['type'] },
] };
