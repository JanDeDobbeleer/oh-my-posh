import Link from '@docusaurus/Link';
import classnames from 'classnames';
import prompts from '../../../generated/segment-prompts.json';
import styles from './styles.module.css';

export default function SegmentCard({ segment, showTemplate = false, authLabel }) {
  const { prompt, template } = prompts[segment.id];

  return (
    <Link to={`/docs/segments/${segment.group}/${segment.id}`} className={classnames(styles.card, { [styles.large]: showTemplate })}>
      <span className={classnames(styles.prompt, 'omp-dark-window')} aria-hidden="true">
        {prompt ? <span dangerouslySetInnerHTML={{ __html: prompt }} /> : segment.type}
      </span>
      <span className={styles.text}>
        <span className={styles.heading}>
          <strong className={styles.name}>{segment.name}</strong>
          {authLabel && (
            <svg className={styles.auth} viewBox="0 0 24 24" width="15" height="15" role="img" aria-label={authLabel}>
              <title>{authLabel}</title>
              <path d="M7 11V7a5 5 0 0 1 10 0v4M5 11h14v10H5z" />
            </svg>
          )}
          <code className={styles.type}>{segment.type}</code>
        </span>
        <span className={styles.description}>{segment.description}</span>
        {showTemplate && template && <code className={styles.template}>{template.trim()}</code>}
      </span>
    </Link>
  );
}
