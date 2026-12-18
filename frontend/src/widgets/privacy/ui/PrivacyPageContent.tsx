import { policySections } from "./policySections";
import styles from "./PrivacyPageContent.module.css";

export function PrivacyPageContent() {
  return (
    <div className={styles.layout}>
      <nav className={styles.contents} aria-label="Разделы политики">
        <details open>
          <summary>Содержание</summary>
          <ol>
            {policySections.map(({ id, title }) => (
              <li key={id}>
                <a href={`#${id}`}>{title}</a>
              </li>
            ))}
          </ol>
        </details>
      </nav>
      <article className={styles.document} aria-label={policySections[0].title}>
        {policySections.map(({ id, title, content }) => (
          <section key={id} id={id} aria-labelledby={`${id}-title`}>
            <h2 id={`${id}-title`}>{title}</h2>
            {content}
          </section>
        ))}
      </article>
    </div>
  );
}
