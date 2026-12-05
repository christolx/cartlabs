import type { FormEvent, ReactNode } from "react";

type ReasonFormProps = {
  /** Disclosure label, e.g. "Suspend listing". */
  summary: ReactNode;
  /** Consequence shown above the field. */
  description: ReactNode;
  label: string;
  /** Form field name read by the submit handler. */
  name: string;
  minLength: number;
  required?: boolean;
  danger: boolean;
  busy: boolean;
  submitLabel: ReactNode;
  className?: string;
  onSubmit: (event: FormEvent<HTMLFormElement>) => void;
};

/** Collapsible confirm-with-reason form used by moderation actions. */
export function ReasonForm({
  summary,
  description,
  label,
  name,
  minLength,
  required = true,
  danger,
  busy,
  submitLabel,
  className,
  onSubmit,
}: ReasonFormProps) {
  return (
    <details className={className}>
      <summary>{summary}</summary>
      <form className="stack-form compact-form" onSubmit={onSubmit}>
        <p>{description}</p>
        <label>
          <span>{label}</span>
          <textarea
            name={name}
            minLength={minLength}
            maxLength={500}
            rows={3}
            required={required}
          />
        </label>
        <button
          className={danger ? "button button-danger" : "button button-primary"}
          disabled={busy}
        >
          {submitLabel}
        </button>
      </form>
    </details>
  );
}
