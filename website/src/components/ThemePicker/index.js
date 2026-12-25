import { useState } from 'react';
import classnames from 'classnames';
import hero from '../../../generated/hero.json';
import styles from './styles.module.css';

const { themes } = hero;

function Prompt({ svg, children }) {
  return (
    <div className={styles.line}>
      <span dangerouslySetInnerHTML={{ __html: svg }} />
      {children}
    </div>
  );
}

export default function ThemePicker() {
  const [selected, setSelected] = useState(themes[0]);

  return (
    <>
      <div className={styles.list} role="group" aria-label="Themes to try on">
        {themes.map((theme) => (
          <button
            key={theme.name}
            type="button"
            aria-pressed={theme === selected}
            onClick={() => setSelected(theme)}
            onFocus={() => setSelected(theme)}
            onMouseEnter={() => setSelected(theme)}
          >
            {theme.name}
          </button>
        ))}
      </div>
      <div className={classnames('omp-frame', 'omp-dark-window', styles.window)} aria-hidden="true">
        <div className="omp-frame-bar">
          <span className={styles.title}>{selected.name}</span>
          <span className="omp-frame-controls">− □ ×</span>
        </div>
        <div key={selected.name} className={styles.screen}>
          <Prompt svg={selected.prompt}>git status</Prompt>
          <div className={styles.output}>
            {'On branch main\nYour branch is ahead of \'origin/main\' by 1 commit.\n\n        modified:   index.js\n'}
          </div>
          <Prompt svg={selected.prompt}><span className={styles.cursor} /></Prompt>
        </div>
      </div>
    </>
  );
}
