import Link from '@docusaurus/Link';
import classnames from 'classnames';
import styles from './styles.module.css';

export function CardGrid({ children }) {
  return <div className={styles.grid}>{children}</div>;
}

// Without a preview the name takes its place in the dark strip.
export default function Card({ to, preview, name, badge, type, description, template, large = false }) {
  return (
    <Link to={to} className={classnames(styles.card, { [styles.large]: large })}>
      <span className={classnames(styles.prompt, 'omp-dark-window')} aria-hidden={preview ? true : undefined}>
        {preview ?? <strong className={styles.title}>{name}</strong>}
      </span>
      <span className={styles.text}>
        {preview && (
          <span className={styles.heading}>
            <strong className={styles.name}>{name}</strong>
            {badge}
            {type && <code className={styles.type}>{type}</code>}
          </span>
        )}
        <span className={styles.description}>{description}</span>
        {template && <code className={styles.template}>{template}</code>}
      </span>
    </Link>
  );
}
