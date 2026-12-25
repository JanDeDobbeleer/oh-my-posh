import { useEffect, useMemo, useRef, useState } from 'react';
import classnames from 'classnames';
// A static import so the first prompt is in the page's HTML before any script runs.
import hero from '../../../generated/hero.json';
import { buildTimeline } from './timeline.mjs';
import styles from './styles.module.css';

const { scenes } = hero;

function Prompt({ svg, className }) {
  if (!svg) {
    return null;
  }

  return <span className={className} dangerouslySetInnerHTML={{ __html: svg }} />;
}

function FinishedCommand({ step }) {
  return (
    <>
      <div className={styles.line}>
        <Prompt svg={step.transient} />
        {step.command}
      </div>
      {step.output.map((line) => (
        <div key={line} className={styles.output}>{line}</div>
      ))}
    </>
  );
}

function ActivePrompt({ step, frame }) {
  return (
    <div className={styles.line}>
      <Prompt svg={step.left} />
      {step.command?.slice(0, frame.typed)}
      <span className={styles.cursor} />
      <Prompt
        svg={frame.showTooltip ? step.tooltip : step.right}
        className={classnames(styles.right, { [styles.ownLine]: frame.showTooltip })}
      />
    </div>
  );
}

function ShellScreen({ steps, frame }) {
  const finishedSteps = steps.slice(0, frame.entered ? frame.step + 1 : frame.step);

  return (
    <div className={styles.lines}>
      {finishedSteps.map((step, index) => (
        <FinishedCommand key={index} step={step} />
      ))}
      {!frame.entered && <ActivePrompt step={steps[frame.step]} frame={frame} />}
    </div>
  );
}

function AgentStep({ step, submitted }) {
  return (
    <>
      {step.output.map(({ action, target, detail }) => (
        <div key={`${action} ${target}`} className={styles.line}>
          {action && <strong>{action} </strong>}
          {target}
          {detail && <span className={styles.detail}> {detail}</span>}
        </div>
      ))}
      {submitted && <div className={styles.request}>❯ {step.command}</div>}
    </>
  );
}

function Picker({ title, options, selected }) {
  return (
    <>
      <strong>{title}</strong>
      {options.map((option) => (
        <div key={option} className={option === selected ? styles.selected : styles.detail}>
          {option === selected ? '❯' : ' '} {option}
        </div>
      ))}
    </>
  );
}

function AgentScreen({ steps, frame }) {
  const current = steps[frame.step];
  const working = !current.command && !current.picker && frame.step < steps.length - 1;

  return (
    <>
      <div className={styles.transcript}>
        <div className={styles.lines}>
          {steps.slice(0, frame.step + 1).map((step, index) => (
            <AgentStep
              key={index}
              step={step}
              submitted={step.command && (index < frame.step || frame.entered)}
            />
          ))}
          {current.picker && <Picker {...current.picker} />}
          {working && <div className={styles.thinking}>Thinking…</div>}
        </div>
      </div>
      <div className={styles.input}>
        {!frame.entered && current.command?.slice(0, frame.typed)}
        <span className={styles.cursor} />
      </div>
      <div className={styles.line}>
        <Prompt svg={current.left} />
        <Prompt svg={current.right} className={classnames(styles.right, styles.ownLine)} />
      </div>
    </>
  );
}

function useInView(ref) {
  const [inView, setInView] = useState(false);

  useEffect(() => {
    const observer = new IntersectionObserver(([entry]) => setInView(entry.isIntersecting), { threshold: 0.3 });
    observer.observe(ref.current);

    return () => observer.disconnect();
  }, [ref]);

  return inView;
}

export default function HomeTerminal() {
  const [position, setPosition] = useState({ scene: 0, frame: 0 });
  const [playing, setPlaying] = useState(true);
  const windowRef = useRef(null);
  const tabsRef = useRef(null);
  const inView = useInView(windowRef);

  const scene = scenes[position.scene];
  const timeline = useMemo(() => buildTimeline(scene.steps), [scene]);
  const frame = timeline[position.frame];
  const Screen = scene.agent ? AgentScreen : ShellScreen;

  useEffect(() => {
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
      setPlaying(false);
      setPosition({ scene: 0, frame: buildTimeline(scenes[0].steps).length - 1 });
    }
  }, []);

  useEffect(() => {
    if (!playing || !inView) {
      return undefined;
    }

    const timer = setTimeout(() => {
      setPosition(({ scene: current, frame: index }) => {
        if (index + 1 < timeline.length) {
          return { scene: current, frame: index + 1 };
        }

        return { scene: (current + 1) % scenes.length, frame: 0 };
      });
    }, frame.duration);

    return () => clearTimeout(timer);
  }, [playing, inView, timeline, frame]);

  // scrollIntoView would also scroll the page, every time the animation moves to the next scene.
  useEffect(() => {
    const tabs = tabsRef.current;
    const tab = tabs.children[position.scene];
    tabs.scrollLeft = tab.offsetLeft - tabs.offsetLeft - (tabs.clientWidth - tab.offsetWidth) / 2;
  }, [position.scene]);

  // Paused, a scene has no way to play to its end, so it opens on the finished terminal.
  const showScene = (index) => {
    setPosition({ scene: index, frame: playing ? 0 : buildTimeline(scenes[index].steps).length - 1 });
  };

  return (
    <div ref={windowRef} className={classnames('omp-frame', 'omp-dark-window', styles.window)}>
      <div className={classnames('omp-frame-bar', styles.titleBar)}>
        <button
          type="button"
          className={styles.toggle}
          aria-label={playing ? 'Pause the animation' : 'Play the animation'}
          onClick={() => setPlaying(!playing)}
        >
          <svg viewBox="0 0 16 16" width="14" height="14" fill="currentColor" aria-hidden="true">
            <path d={playing ? 'M3 2h4v12H3zM9 2h4v12H9z' : 'M4 2l10 6-10 6z'} />
          </svg>
        </button>
        <div ref={tabsRef} className={styles.scenes} role="group" aria-label="Terminal demos">
          {scenes.map(({ id, label }, index) => (
            <button
              key={id}
              type="button"
              className={styles.scene}
              aria-pressed={index === position.scene}
              onClick={() => showScene(index)}
            >
              {label}
            </button>
          ))}
        </div>
        <span className="omp-frame-controls" aria-hidden="true">− □ ×</span>
      </div>
      <div className={styles.screen} aria-hidden="true">
        <Screen steps={scene.steps} frame={frame} />
      </div>
    </div>
  );
}
