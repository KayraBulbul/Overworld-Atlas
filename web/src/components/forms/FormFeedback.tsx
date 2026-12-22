export type Feedback = { kind: 'error' | 'success'; message: string }

export function FormError({ message }: { message: string | null }) {
  return message ? (
    <p className="form-error" role="alert">
      {message}
    </p>
  ) : null
}

export function FormFeedback({ feedback }: { feedback: Feedback | null }) {
  return feedback?.kind === 'success' ? (
    <p className="form-success-note" role="status">
      {feedback.message}
    </p>
  ) : (
    <FormError message={feedback?.message ?? null} />
  )
}
