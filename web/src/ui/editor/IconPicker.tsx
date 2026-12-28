import { useDeferredValue, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { source } from '../../data/source'
import { useRequest } from '../../state/useRequest'
import { AppIcon } from '../AppIcon'
import { SearchIcon, UploadIcon } from '../icons'

export const IMAGE_TYPES = '.svg,.png,.webp,.jpg,.jpeg,.gif,.ico'

interface IconPickerProps {
  /** Name to search for at first. */
  name: string
  selected: string
  onSelect: (icon: string) => void
  /** More buttons next to the one for uploading. */
  children?: ReactNode
}

export function IconPicker({ name, selected, onSelect, children }: IconPickerProps) {
  const [query, setQuery] = useState(name)
  const search = useDeferredValue(query.trim())
  const { data, error } = useRequest(`icons ${search}`, () => source.searchIcons(search))
  const [uploadError, setUploadError] = useState<string | null>(null)
  const file = useRef<HTMLInputElement>(null)

  const upload = async (image: File | undefined) => {
    if (!image) return
    setUploadError(null)
    try {
      onSelect(await source.uploadIcon(image))
    } catch (problem) {
      setUploadError((problem as Error).message)
    }
  }

  return (
    <div className="icon-picker">
      <div className="toolbar">
        <div className="search">
          <SearchIcon />
          <input
            type="text"
            autoFocus
            autoComplete="off"
            spellCheck={false}
            placeholder="Search more than 3,000 app icons"
            aria-label="Search icons"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={(event) => event.key === 'Enter' && event.preventDefault()}
          />
        </div>
        <button type="button" className="button" onClick={() => file.current?.click()}>
          <UploadIcon />
          Upload your own
        </button>
        <input ref={file} type="file" accept={IMAGE_TYPES} hidden onChange={(event) => upload(event.target.files?.[0])} />
        {children}
      </div>
      {uploadError && <p className="problem">{uploadError}</p>}
      {data && data.length > 0 && (
        <ul>
          {data.map((icon) => (
            <li key={icon.id}>
              <button type="button" aria-pressed={icon.id === selected} onClick={() => onSelect(icon.id)}>
                <AppIcon icon={icon.id} />
                <span>{icon.name}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
      {data?.length === 0 && <p className="empty">No icon has this name. Try a shorter word, or upload your own.</p>}
      {!data && <p className="empty">{error ? `${error}. You can still upload your own.` : 'Searching'}</p>}
      <p className="note">
        Icons from{' '}
        <a href="https://selfh.st/icons/" target="_blank" rel="noopener noreferrer">
          selfh.st
        </a>
        , CC BY 4.0
      </p>
    </div>
  )
}
