/** A value as text, with its unit small next to the number. */
export function Reading({ text }: { text: string }) {
  const [, number, unit] = /^([\d.,]+)(.*)$/.exec(text) ?? ['', text, '']
  return (
    <>
      {number}
      {unit && <small>{unit}</small>}
    </>
  )
}
