// The renderer draws a whole terminal window: chrome, the prompt with the left and right prompts on
// its last row, a cursor and a watermark. The website draws its own window and types between the two
// prompts, so this cuts that row into a left and a right SVG and drops everything else.
const FONT_SIZE = 16;
const CURSOR = '_';
// A right-aligned block is pushed there with spaces. No segment pads itself with this many.
const MINIMUM_GAP = 10;
const ALIGNMENT_PADDING = new RegExp(`^ {${MINIMUM_GAP},}$`);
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

// A filler joins a left and a right block with one element per repeated character, where alignment
// alone leaves a single run of spaces.
function findGap(elements) {
  const padding = elements.findIndex(({ type, text }) => type === 'text' && ALIGNMENT_PADDING.test(text));

  if (padding !== -1) {
    return { start: padding, end: padding + 1 };
  }

  for (let start = 0; start < elements.length; start += 1) {
    const { text } = elements[start];
    let end = start;

    while (text && elements[end]?.text === text) {
      end += 1;
    }

    if (end - start >= MINIMUM_GAP) {
      return { start, end };
    }
  }

  return null;
}

function endOf(elements) {
  return Math.max(...elements.map(({ x, width }) => x + width));
}

function splitRow(elements, top, metrics) {
  const gap = findGap(elements) ?? { start: elements.length, end: elements.length };
  const cropPart = (start, end) => {
    const part = elements.slice(start, end);

    return part.some(isVisible) ? crop(part, part[0].x, elements[end]?.x ?? endOf(part), top, metrics) : null;
  };

  return {
    left: cropPart(0, gap.start),
    fill: cropPart(gap.start, gap.end),
    right: cropPart(gap.end, elements.length),
  };
}

function isVisible({ type, text }) {
  return type === 'rect' || text.trim() !== '';
}

// `above` holds the rows before the one with the cursor, each cut into its left block, filler and
// right block.
export function splitRows(svg, metrics) {
  const elements = parseElements(svg);
  const cursorIndex = elements.findIndex(({ type, text }) => type === 'text' && text === CURSOR);

  if (cursorIndex === -1) {
    throw new Error('the rendered prompt has no cursor to split on');
  }

  const cursor = elements[cursorIndex];
  const rowHeight = metrics.LINE_HEIGHT * FONT_SIZE;
  // The renderer puts the baseline three quarters down the row (src/svg/svg.go's baselineRatio).
  const top = cursor.y - rowHeight * 0.75;
  // A background starts above the baseline of its own text, by less than a row. The margin absorbs
  // the two decimals coordinates are rounded to.
  const rowOf = ({ y }) => Math.ceil((y - cursor.y) / rowHeight - 0.01);
  const beforeCursor = elements.slice(0, cursorIndex);
  const cursorRow = beforeCursor.filter((element) => rowOf(element) === 0);
  const leftEnd = cursorRow.find(({ type, text }) => type === 'text' && ALIGNMENT_PADDING.test(text)) ?? cursor;
  const promptElements = cursorRow.filter(isVisible);
  const left = promptElements.filter(({ x }) => x < leftEnd.x);
  const right = [
    ...promptElements.filter(({ x }) => x >= leftEnd.x),
    ...elements.slice(cursorIndex + 1).filter((element) => isVisible(element) && rowOf(element) === 0),
  ];
  const rowsAbove = Math.max(0, ...beforeCursor.map((element) => -rowOf(element)));

  return {
    above: Array.from({ length: rowsAbove }, (_, index) => {
      const row = index - rowsAbove;

      return splitRow(beforeCursor.filter((element) => rowOf(element) === row), top + row * rowHeight, metrics);
    }),
    left: crop(left, left[0]?.x, leftEnd.x, top, metrics),
    right: crop(right, right[0]?.x, endOf(right), top, metrics),
  };
}

export function splitPrompt(svg, metrics) {
  const { above, left, right } = splitRows(svg, metrics);

  if (above.length) {
    throw new Error('the rendered prompt spans more than one row');
  }

  return { left, right };
}

export function promptText(svg) {
  const elements = parseElements(svg);

  return elements
    .slice(0, elements.findIndex(({ text }) => text === CURSOR))
    .map(({ text }) => text)
    .join('')
    .trim();
}
