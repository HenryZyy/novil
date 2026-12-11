import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import type { Library, User } from '../../api/client'
import {
  useCurrentUser,
  useDeleteUser,
  useDeleteUserAvatar,
  useLibraries,
  useResetPassword,
  useSetUserLibraries,
  useUpdateUser,
  useUser,
} from '../../api/queries'
import { Avatar } from '../../components/Avatar'
import { ConfirmDialog } from '../../components/ConfirmDialog'
import { Icon } from '../../components/Icon'
import { PromptDialog } from '../../components/PromptDialog'

export function UserAdmin() {
  const { uuid = '' } = useParams()
  const user = useUser(uuid)

  return (
    <>
      <p className="back-link">
        <Link to="/admin/users">
          <Icon name="chevronLeft" size={16} /> Users
        </Link>
      </p>
      {user.isPending ? (
        <p>Loading…</p>
      ) : user.isError ? (
        <p className="error">{user.error.message}</p>
      ) : (
        <UserDetails user={user.data} />
      )}
    </>
  )
}

type Dialog = 'rename' | 'password' | 'picture' | 'delete' | null

function UserDetails({ user }: { user: User }) {
  const me = useCurrentUser()
  const self = user.id === me.id
  const update = useUpdateUser()
  const reset = useResetPassword()
  const removeAvatar = useDeleteUserAvatar()
  const remove = useDeleteUser()
  const navigate = useNavigate()
  const [dialog, setDialog] = useState<Dialog>(null)
  const [notice, setNotice] = useState('')
  const close = () => setDialog(null)

  return (
    <>
      <header className="user-head">
        <Avatar user={user} size={64} />
        <div>
          <h1>{user.username}</h1>
          <p className="muted">
            {user.role === 'admin' ? 'Admin' : 'User'} · joined{' '}
            {new Date(user.createdAt).toLocaleDateString(undefined, { dateStyle: 'medium' })} ·{' '}
            {user.mustChangePassword ? 'still has the starting password' : 'has set a password'}
          </p>
        </div>
      </header>
      {notice && <p className="muted">{notice}</p>}

      <section className="user-section">
        <h2>Account</h2>
        <dl className="user-fields">
          <div>
            <dt>Username</dt>
            <dd>
              {user.username}
              <button onClick={() => setDialog('rename')}>Rename</button>
            </dd>
          </div>
          <div>
            <dt>Role</dt>
            <dd>
              {/* Admins can't change their own role, so there's always one left. */}
              <select
                value={user.role}
                disabled={self || update.isPending}
                onChange={(e) => update.mutate({ uuid: user.uuid, role: e.target.value as User['role'] })}
                aria-label="Role"
                title={self ? "You can't change your own role" : undefined}
              >
                <option value="user">User</option>
                <option value="admin">Admin</option>
              </select>
            </dd>
          </div>
          <div>
            <dt>Password</dt>
            <dd>
              <button onClick={() => setDialog('password')}>Reset password</button>
            </dd>
          </div>
          <div>
            <dt>Profile picture</dt>
            <dd>
              {user.hasAvatar ? (
                <button onClick={() => setDialog('picture')}>Remove picture</button>
              ) : (
                <span className="muted">None</span>
              )}
            </dd>
          </div>
        </dl>
        {update.isError && <p className="error">{update.error.message}</p>}
      </section>

      <LibraryAccess key={user.uuid} user={user} />

      {!self && (
        <section className="user-section">
          <h2>Delete account</h2>
          <p className="muted">Deletes {user.username} with their reading progress, lists, bookmarks and notes.</p>
          <p>
            <button className="danger-button" onClick={() => setDialog('delete')}>
              Delete {user.username}
            </button>
          </p>
        </section>
      )}

      {dialog === 'rename' && (
        <PromptDialog
          title={`Rename ${user.username}`}
          label="New username"
          hint={'3 to 32 letters, digits, ".", "_" or "-".'}
          initialValue={user.username}
          submitLabel="Rename"
          input={{ pattern: '[a-zA-Z0-9._\\-]{3,32}', autoComplete: 'off' }}
          onSubmit={async (username) => {
            if (username !== user.username) await update.mutateAsync({ uuid: user.uuid, username })
          }}
          onClose={close}
        />
      )}
      {dialog === 'password' && (
        <PromptDialog
          title={`Reset ${user.username}'s password`}
          label="New starting password"
          hint="At least 8 characters. They're logged out and pick their own password after logging in."
          submitLabel="Reset password"
          input={{ type: 'password', minLength: 8, autoComplete: 'new-password' }}
          onSubmit={async (password) => {
            await reset.mutateAsync({ uuid: user.uuid, password })
            setNotice(`${user.username}'s password was reset.`)
          }}
          onClose={close}
        />
      )}
      {dialog === 'picture' && (
        <ConfirmDialog
          title={`Remove ${user.username}'s profile picture?`}
          confirmLabel="Remove picture"
          busyLabel="Removing…"
          onConfirm={() => removeAvatar.mutateAsync(user.uuid)}
          onClose={close}
        >
          <p>They'll show their initial instead, until they upload a new picture.</p>
        </ConfirmDialog>
      )}
      {dialog === 'delete' && (
        <ConfirmDialog
          title={`Delete ${user.username}?`}
          confirmLabel="Delete account"
          onConfirm={async () => {
            await remove.mutateAsync(user.uuid)
            navigate('/admin/users', { replace: true })
          }}
          onClose={close}
        >
          <p>Their reading progress, lists, bookmarks and notes are deleted too.</p>
          <p className="muted">This can't be undone.</p>
        </ConfirmDialog>
      )}
    </>
  )
}

function LibraryAccess({ user }: { user: User }) {
  const libraries = useLibraries()
  const save = useSetUserLibraries()
  const [all, setAll] = useState(user.allLibraries)
  const [chosen, setChosen] = useState(user.libraryIds)
  const changed =
    all !== user.allLibraries ||
    chosen.length !== user.libraryIds.length ||
    chosen.some((id) => !user.libraryIds.includes(id))

  const toggle = (lib: Library, on: boolean) =>
    setChosen((ids) => (on ? [...ids, lib.id] : ids.filter((id) => id !== lib.id)))

  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate({ uuid: user.uuid, all, libraryIds: chosen })
  }

  if (user.role === 'admin') {
    return (
      <section className="user-section">
        <h2>Libraries</h2>
        <p className="muted">Admins can read every library.</p>
      </section>
    )
  }

  return (
    <section className="user-section">
      <h2>Libraries</h2>
      <form onSubmit={submit} className="access-form">
        <label className="checkbox">
          <input type="radio" name="access" checked={all} onChange={() => setAll(true)} /> All libraries, also ones
          added later
        </label>
        <label className="checkbox">
          <input type="radio" name="access" checked={!all} onChange={() => setAll(false)} /> Only these:
        </label>
        {libraries.isError ? (
          <p className="error">{libraries.error.message}</p>
        ) : !libraries.data ? (
          <p className="muted">Loading…</p>
        ) : libraries.data.length === 0 ? (
          <p className="muted">There are no libraries yet.</p>
        ) : (
          <ul className="access-list">
            {libraries.data.map((lib) => (
              <li key={lib.id}>
                <label className="checkbox">
                  <input
                    type="checkbox"
                    checked={all || chosen.includes(lib.id)}
                    disabled={all}
                    onChange={(e) => toggle(lib, e.target.checked)}
                  />
                  {lib.name}
                </label>
              </li>
            ))}
          </ul>
        )}
        {!all && chosen.length === 0 && (
          <p className="muted">With no library chosen, {user.username} sees no books at all.</p>
        )}
        {save.isError && <p className="error">{save.error.message}</p>}
        <p className="actions">
          <button type="submit" className="primary" disabled={!changed || save.isPending}>
            {save.isPending ? 'Saving…' : 'Save'}
          </button>
          {save.isSuccess && !changed && <span className="muted">Saved.</span>}
        </p>
      </form>
    </section>
  )
}
