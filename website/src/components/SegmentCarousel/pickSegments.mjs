// A segment without a background is a few loose characters, which shows little on a card this size.
function isShowcase({ id }, prompts) {
  return prompts[id].prompt?.includes('<rect') && Boolean(prompts[id].template);
}

function shuffle(items, random) {
  const shuffled = [...items];

  for (let index = shuffled.length - 1; index > 0; index -= 1) {
    const other = Math.floor(random() * (index + 1));
    [shuffled[index], shuffled[other]] = [shuffled[other], shuffled[index]];
  }

  return shuffled;
}

// Takes one segment of every group before a second of any: most segments show the version of some
// tool, and a plain draw comes up with little else.
export function pickSegments(segments, prompts, count, random) {
  const seen = {};

  return shuffle(segments.filter((segment) => isShowcase(segment, prompts)), random)
    .map((segment) => {
      seen[segment.group] = (seen[segment.group] ?? 0) + 1;

      return { segment, round: seen[segment.group] };
    })
    .sort((a, b) => a.round - b.round)
    .slice(0, count)
    .map(({ segment }) => segment);
}
