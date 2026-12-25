import { useEffect, useRef, useState } from 'react';
import Link from '@docusaurus/Link';
import { usePluginData } from '@docusaurus/useGlobalData';
import prompts from '../../../generated/segment-prompts.json';
import SegmentCard from '../SegmentCard';
import { pickSegments } from './pickSegments.mjs';
import styles from './styles.module.css';

const COUNT = 12;

function Arrow({ label, path, onClick }) {
  return (
    <button type="button" className={styles.arrow} aria-label={label} onClick={onClick}>
      <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
        <path d={path} strokeLinecap="round" strokeLinejoin="round" />
      </svg>
    </button>
  );
}

export default function SegmentCarousel() {
  const { segments } = usePluginData('oh-my-posh-segments');
  // The server cannot know what the browser will draw, so the first render is a fixed pick.
  const [picked, setPicked] = useState(() => pickSegments(segments, prompts, COUNT, () => 0.5));
  const trackRef = useRef(null);

  useEffect(() => setPicked(pickSegments(segments, prompts, COUNT, Math.random)), [segments]);

  // Past either end it continues at the other one.
  const move = (direction) => {
    const track = trackRef.current;
    const end = track.scrollWidth - track.clientWidth;
    const target = track.scrollLeft + direction * track.clientWidth;
    const behavior = window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth';

    if (direction > 0 && track.scrollLeft >= end - 1) {
      track.scrollTo({ left: 0, behavior });
      return;
    }

    if (direction < 0 && track.scrollLeft <= 1) {
      track.scrollTo({ left: end, behavior });
      return;
    }

    track.scrollTo({ left: target, behavior });
  };

  return (
    <>
      <div className={styles.header}>
        <div>
          <h2>Segments for every use case</h2>
          <p>
            Each one shows a single piece of information, only when you need it. A template decides how it reads.
          </p>
        </div>
        <div className={styles.arrows}>
          <Link to="/docs/segments/overview">Browse all segments</Link>
          <Arrow label="Previous segments" path="M15 5l-7 7 7 7" onClick={() => move(-1)} />
          <Arrow label="Next segments" path="M9 5l7 7-7 7" onClick={() => move(1)} />
        </div>
      </div>
      <ul ref={trackRef} className={styles.track} aria-label="A selection of segments">
        {picked.map((segment) => (
          <li key={segment.id}>
            <SegmentCard segment={segment} showTemplate />
          </li>
        ))}
      </ul>
    </>
  );
}
