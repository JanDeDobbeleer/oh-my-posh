// The renderer draws a whole terminal window: chrome, one prompt row holding the left and right
// prompts, a cursor and a watermark. The homepage draws its own window and types between the two
// prompts, so this cuts the row into a left and a right SVG and drops everything else.
const FONT_SIZE = 16;
const CURSOR = '_';
// A right-aligned block is pushed there with spaces. No segment pads itself with this many.
const ALIGNMENT_PADDING = /^ {10,}$/;
const ELEMENT = /<(rect|text)\b([^>]*?)(?:\/>|>([^<]*)<\/text>)/g;

function attribute(attributes, name) {
  return Number(attributes.match(new RegExp(`\\s${name}="([^"]*)"`))?.[1]);
}

function parseElements(svg) {
  return Array.from(svg.matchAll(ELEMENT), ([markup, type, attributes, text = '']) => ({
    markup,
    type,
    text,
    chrome: attributes.includes('class="omp-window'),
    x: attribute(attributes, 'x'),
    y: attribute(attributes, 'y'),
    width: attribute(attributes, type === 'rect' ? 'width' : 'textLength'),
  })).filter(({ chrome }) => !chrome);
}

function crop(elements, from, to, top, metrics) {
  if (!elements.length) {
    return null;
  }

  const width = to - from;
  const height = metrics.LINE_HEIGHT * FONT_SIZE;
  const em = (value) => `${Number((value / FONT_SIZE).toFixed(4))}em`;
  const round = (value) => Number(value.toFixed(2));

  // Sized in em so a prompt follows the terminal's font size, and dropped by the space below the
  // baseline so text typed next to it sits on the same line. The glyphs' own size goes on the group:
  // on the svg it would redefine the em that its width and height are measured in.
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${round(from)} ${round(top)} ${round(width)} ${round(height)}" ` +
    `width="${em(width)}" height="${em(height)}" font-family="${metrics.FONT_FAMILY}" ` +
    `style="vertical-align:-${em(height / 4)}"><g font-size="${FONT_SIZE}">${elements.map(({ markup }) => markup).join('')}</g></svg>`;
}

export function splitPrompt(svg, metrics) {
  const elements = parseElements(svg);
  const cursorIndex = elements.findIndex(({ type, text }) => type === 'text' && text === CURSOR);

  if (cursorIndex === -1) {
    throw new Error('the rendered prompt has no cursor to split on');
  }

  const cursor = elements[cursorIndex];
  // The renderer puts the baseline three quarters down the row (src/svg/svg.go's baselineRatio).
  const top = cursor.y - metrics.LINE_HEIGHT * FONT_SIZE * 0.75;
  const isVisible = ({ type, text }) => type === 'rect' || text.trim() !== '';
  const beforeCursor = elements.slice(0, cursorIndex);
  const leftEnd = beforeCursor.find(({ type, text }) => type === 'text' && ALIGNMENT_PADDING.test(text)) ?? cursor;
  const promptElements = beforeCursor.filter(isVisible);
  const left = promptElements.filter(({ x }) => x < leftEnd.x);
  const right = [
    ...promptElements.filter(({ x }) => x >= leftEnd.x),
    ...elements.slice(cursorIndex + 1).filter((element) => isVisible(element) && element.y <= cursor.y),
  ];

  if (promptElements.some(({ type, y }) => type === 'text' && y !== cursor.y)) {
    throw new Error('the rendered prompt spans more than one row');
  }

  return {
    left: crop(left, left[0]?.x, leftEnd.x, top, metrics),
    right: crop(right, right[0]?.x, Math.max(...right.map(({ x, width }) => x + width)), top, metrics),
  };
}
