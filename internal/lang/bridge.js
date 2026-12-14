import {
  buildMessage, createQueryManager, createStore, createStreamingParser, enrichErrors,
  evaluate, evaluateRoot, isElementNode, mergeStatements, parseMessage, parseStructuredRules,
  resolveStateField, validate,
} from '@openuidev/lang-core';
import { content, library, spec } from './catalog.js';

// Goja has no browser event loop. Only the host advances periodic queries.
const intervals = new Map();
let clock = 0, timerID = 0;
globalThis.setInterval = (run, ms) => {
  const period = Math.max(1000, ms);
  intervals.set(++timerID, { run, period, due: clock + period });
  return timerID;
};
globalThis.clearInterval = id => intervals.delete(id);
// lang-core also reports query errors through the query snapshot. Never log
// arguments, field values, or private server errors to the desktop console.
globalThis.console = { warn: () => {}, error: () => {} };

const validators = {
  url: v => v && !validURL(v) ? 'Enter an absolute URL with a host' : undefined,
  pattern: (v, re) => v && !matches(re, v) ? 'Invalid format' : undefined,
};
function fieldError(field) {
  const rules = parseStructuredRules(field.rules).filter(r => Object.hasOwn(
    spec.schema.$defs.Input.properties.rules.properties, r.type));
  const error = validate(field.value, rules, validators);
  return error ? error + '.' : '';
}
function accepts(slot, name) {
  return (slot.anyOf ?? [slot]).some(s => s.$ref === `#/$defs/${name}`);
}
function text(value) {
  return typeof value === 'string' ? value : '';
}

// Action-shaped data must not become a plan. Check the actual expression
// before lang-core evaluates it and loses the distinction from object literals.
function actionExpression(node) {
  if (node?.k === 'Ternary') return actionExpression(node.then) && actionExpression(node.else);
  if (node?.k !== 'Comp') return false;
  if (node.name === 'Action') return node.args[0]?.k === 'Arr' && node.args[0].els.every(actionExpression);
  return ['ToAssistant', 'OpenUrl', 'Set', 'Reset', 'Run'].includes(node.name);
}
function guardActions(root, seen = new Set()) {
  if (!root || typeof root !== 'object' || seen.has(root)) return;
  seen.add(root);
  const props = isElementNode(root) && root.typeName === 'Button' ? root.props :
    root.k === 'Comp' && root.name === 'Button' ? root.mappedProps : null;
  if (props?.action && !actionExpression(props.action)) delete props.action;
  for (const child of Object.values(root)) guardActions(child, seen);
}

const version = `${spec.id}@${spec.version}`;
let parser, result, store, queries, allowed, ready, source, issues, actionError;
const controls = new Map(), invalid = new Set(), pending = new Map(), mutations = new Map();
let events = [], requests = [], focus;
const context = {
  getState: name => store.get(name),
  resolveRef: id => mutations.get(id) ?? queries.getResult(id),
};
function request(kind, name, args) {
  if (!allowed[kind]?.includes(name)) throw new Error('Tool not authorized');
  if (pending.size >= 64) throw new Error('Too many pending requests');
  return new Promise((resolve, reject) => {
    const id = nextToolID();
    pending.set(id, { resolve, reject });
    requests.push({ id, kind, name, args });
  });
}
function reset(tools) {
  queries?.dispose();
  intervals.clear();
  pending.clear();
  mutations.clear();
  invalid.clear();
  controls.clear();
  allowed = JSON.parse(tools);
  requests = [];
  events = [];
  actionError = focus = result = null;
  ready = false;
  source = '';
  clock = 0;
  store = createStore();
  parser = createStreamingParser(spec.schema, spec.root);
  queries = createQueryManager({ callTool: (name, args) => request('query', name, args) });
}
function parse(program, complete, append = false) {
  if (ready) {
    // A patch can change the meaning of a statement ID. Never resume a
    // previous action plan or let its query results populate the edited page.
    queries.dispose();
    clock = 0;
    pending.clear();
    mutations.clear();
    queries = createQueryManager({ callTool: (name, args) => request('query', name, args) });
  }
  source = append ? source + program : program;
  ready = complete;
  actionError = null;
  result = append ? parser.push(program, ready) : parser.set(source, ready);
  guardActions(result.root ?? result.rootExpression);
  store.initialize(result.stateDeclarations ?? {}, {});
  if (ready) {
    for (const m of result.mutationStatements) {
      if (!mutations.has(m.statementId)) mutations.set(m.statementId, { status: 'idle' });
    }
  }
}
function syncQueries() {
  if (ready) queries.evaluateStatements(result.queryStatements, context);
}
function issue(code, message, node) {
  return { source: 'runtime', code, message, component: node?.typeName, statementId: node?.statementId };
}
function fieldValue(form, name) {
  const value = form ? store.get(form)?.[name] : store.get(name);
  return value?.value;
}
function fieldState(form, name, kind, binding) {
  return resolveStateField(name, binding, store, context, () => fieldValue(form, name), (_, value) => {
    const entry = { value, componentType: kind.toLowerCase() };
    if (form) store.set(form, { ...store.get(form), [name]: entry });
    else store.set(name, entry);
  });
}
function safeName(name) {
  return typeof name === 'string' && name && !name.startsWith('$') && !(name in Object.prototype);
}

// A projected node contains only data the Go widgets consume. Never serialize
// the parser's AST, expressions, nested props or callbacks to the view.
let count;
function project(node, slot, parent, occurrences, form, index = 0, depth = 0) {
  if (!isElementNode(node)) return null;
  const { typeName: kind, props: p, statementId } = node;
  if (!accepts(slot, kind)) {
    issues.push(issue('invalid-slot', `${kind} is not allowed here`, node));
    return null;
  }
  if (++count > 4096 || depth > 64) throw new Error('Component limit exceeded');
  const name = text(p.name);
  if (['Input', 'Select', 'Form'].includes(kind) && !safeName(name)) {
    issues.push(issue('invalid-name', `Invalid ${kind} name`, node));
    return null;
  }
  if (kind === 'Form') form = name;
  const identity = statementId ?? node.componentId ?? (name || text(p.input?.props?.name) ||
    (kind === 'TabItem' || kind === 'SelectItem' ? text(p.value) : ''));
  const id = `${kind}:${encodeURIComponent(identity)}`;
  const nth = occurrences.get(id) ?? 0;
  occurrences.set(id, nth + 1);
  const key = `${parent}/${id}:${nth}`;
  const out = { kind, key, statementId };
  const props = spec.schema.$defs[kind].properties;
  const children = [];
  // The wire order of Form is name, buttons, fields, unlike its visual order.
  for (const prop of kind === 'Form' ? ['name', 'fields', 'buttons'] : Object.keys(props)) {
    const schema = props[prop], value = p[prop] ?? schema.default;
    if (value == null || prop === 'action' || prop === 'rules') continue;
    if (schema.type === 'string') out[prop] = text(value);
    else if (schema.type === 'boolean') out[prop] = value === true;
    else if (schema.type === 'number' && Number.isFinite(value)) out[prop] = value;
    else if (['labels', 'values', 'data'].includes(prop)) {
      if (!Array.isArray(value) || value.length > 4096 || !value.every(x =>
        (prop !== 'labels' && Number.isFinite(x)) || (prop !== 'values' && typeof x === 'string'))) {
        issues.push(issue('invalid-data', `Invalid ${kind} ${prop}`, node));
        return null;
      }
      out[prop] = prop === 'data' ? value.map(String) : value;
    } else {
      const siblings = new Map();
      const items = schema.items ? value : [value];
      if (!Array.isArray(items)) continue;
      for (const item of items) {
        const child = project(item, schema.items ?? schema, `${key}/${prop}`, siblings, form, children.length, depth + 1);
        if (child) children.push(child);
      }
    }
  }
  if (children.length) out.children = children;
  if (kind === 'Input' || kind === 'Select') {
    const field = fieldState(form, name, kind, p.value);
    out.value = text(field.value);
    const info = { key, form, kind, name, field, binding: p.value, value: out.value, rules: p.rules, children };
    if (invalid.has(key)) out.error = fieldError(info);
    controls.set(key, info);
  } else if (kind === 'Button') {
    out.action = !!p.action?.steps?.length;
    if (out.action) controls.set(key, {
      form, steps: p.action.steps, submit: p.type === 'submit' || (!p.type && !!form && index === 0),
    });
  } else if (kind === 'BarChart' || kind === 'Table') {
    const chart = kind === 'BarChart';
    const length = chart ? out.labels?.length : children[0]?.data?.length;
    if (!length || !children.length || length * children.length > 4096 ||
        children.some(child => (chart ? child.values : child.data)?.length !== length)) {
      issues.push(issue('invalid-data', `Expected non-empty, equal-length ${kind} data`, node));
      return null;
    }
  }
  return out;
}
function formState(form) {
  const fields = Object.create(null);
  for (const item of controls.values()) {
    if (!item.field || item.form !== form) continue;
    const field = fieldState(form, item.name, item.kind, item.binding);
    fields[item.name] = { value: text(field.value ?? item.value), componentType: item.kind.toLowerCase() };
  }
  if (form) return { [form]: fields };
  for (const [key, value] of Object.entries(store.getSnapshot())) if (key.startsWith('$')) fields[key] = value;
  return fields;
}
async function run(steps, form) {
  for (const step of steps) {
    switch (step.type) {
      case 'set': store.set(step.target, evaluate(step.valueAST, context)); break;
      case 'reset':
        for (const key of step.targets) store.set(key, result.stateDeclarations?.[key] ?? null, { pristine: true });
        break;
      case 'run': {
        const id = step.statementId;
        if (step.refType === 'query') { queries.invalidate([id]); break; }
        const m = result.mutationStatements.find(m => m.statementId === id);
        if (!m || mutations.get(id)?.status === 'loading') return;
        mutations.set(id, { status: 'loading' });
        try {
          const data = await request('mutation', evaluate(m.toolAST, context), m.argsAST ? evaluate(m.argsAST, context) : {});
          mutations.set(id, { status: 'success', data });
        } catch (error) {
          mutations.set(id, { status: 'error', error: error.message });
          actionError = issue('tool-error', error.message);
          return;
        }
        break;
      }
      case 'open_url':
      case 'continue_conversation': {
        if (step.type === 'open_url' && !safeURL(step.url)) {
          actionError = issue('unsafe-url', 'Only HTTP(S) links without credentials are allowed');
          return;
        }
        if (events.length >= 256) throw new Error('Event limit exceeded');
        events.push({ type: step.type, humanFriendlyMessage: step.message ?? '',
          params: step.type === 'open_url' ? { url: step.url } : { context: step.context },
          formName: form, formState: formState(form) });
        break;
      }
      default: throw new Error('Unsupported action');
    }
  }
}
function press(key) {
  const button = controls.get(key);
  if (!ready || !button?.steps) return;
  actionError = null;
  if (button.submit) {
    for (const item of controls.values()) {
      if (!item.field || item.form !== button.form) continue;
      if (fieldError(item)) {
        invalid.add(item.key);
        focus ??= item.key;
      }
    }
    if (focus) return;
  }
  run(button.steps, button.form).catch(err => { actionError = issue('action-error', err.message); });
}
function snapshot() {
  issues = ready ? enrichErrors(result.meta.errors, spec.schema, Object.keys(spec.components)) : [];
  controls.clear();
  count = 0;
  const tree = evaluateRoot(result, { ctx: context, library, store, errors: issues });
  const root = project(tree, content, '', new Map());
  if (ready && !root && !issues.length) issues.push(issue('no-root', 'No renderable root component'));
  if (actionError) issues.push(actionError);
  issues.push(...queries.getSnapshot().__openui_errors);
  const output = JSON.stringify({ root, state: store.getSnapshot(), focus, events, requests, issues: ready ? issues : [] });
  events = [];
  requests = [];
  focus = null;
  return output;
}

// Called with values, never generated code. Promises resume between dispatch
// and snapshot when Goja drains its jobs after a host call.
export function dispatch(op, a, b, c) {
  switch (op) {
    case 'spec': return JSON.stringify(spec);
    case 'reset': reset(a); return;
    case 'parse': parse(a, b, c); break;
    case 'edit': {
      const item = controls.get(a);
      if (!item?.field || (item.kind === 'Select' && !item.children.some(o => o.value === b))) return false;
      item.field.setValue(b);
      return true;
    }
    case 'press': press(a); break;
    case 'tick': {
      let fired = false;
      clock = a;
      for (const timer of intervals.values()) if (timer.due <= clock) {
        timer.run();
        timer.due = clock + timer.period;
        fired = true;
      }
      return fired;
    }
    case 'complete': {
      const call = pending.get(a);
      if (!call) return false;
      pending.delete(a);
      if (c) call.reject(new Error(c)); else call.resolve(JSON.parse(b));
      return true;
    }
    case 'patch': return mergeStatements(source, a);
    case 'save': return buildMessage({ content: source, context: JSON.stringify(store.getSnapshot()).replace(/>/g, '\\u003e'),
      attributes: { library: version }, end: ready });
    case 'load': {
      const msg = parseMessage(a);
      if ((msg.attributes.library && msg.attributes.library !== version) ||
          (msg.attributes.libraryVersion && msg.attributes.libraryVersion !== spec.version)) return null;
      if (msg.context && typeof msg.context === 'object' && !Array.isArray(msg.context)) {
        for (const [key, value] of Object.entries(msg.context)) if (safeName(key) || key.startsWith('$')) store.set(key, value);
      }
      return JSON.stringify({ source: msg.content, complete: msg.end || !a.includes(']]>openui:content') });
    }
    case 'snapshot': return snapshot();
    case 'sync': syncQueries(); return;
  }
}
