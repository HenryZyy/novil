import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import type { Library, User } from '../../api/client'
import { useCreateUser, useLibraries, useUsers } from '../../api/queries'
import { Avatar } from '../../components/Avatar'

export function UsersAdmin() {
  const users = useUsers()
  const libraries = useLibraries()

  return (
    <>
      <h1>Users</h1>
      {users.isPending ? (
        <p>Loading…</p>
      ) : users.isError ? (
        <p className="error">{users.error.message}</p>
      ) : (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Username</th>
                <th>Role</th>
                <th>Libraries</th>
                <th>Password</th>
                <th>Created</th>
              </tr>
            </thead>
            <tbody>
              {users.data.map((u) => (
                <UserRow key={u.id} user={u} libraries={libraries.data} />
              ))}
            </tbody>
          </table>
        </div>
      )}
      <AddUserForm />
    </>
  )
}

function UserRow({ user, libraries }: { user: User; libraries: Library[] | undefined }) {
  return (
    <tr>
      <td>
        <Link to={`/admin/users/${user.uuid}`} className="user-cell">
          <Avatar user={user} size={28} />
          {user.username}
        </Link>
      </td>
      <td>{user.role === 'admin' ? 'Admin' : 'User'}</td>
      <td>{accessSummary(user, libraries)}</td>
      <td>{user.mustChangePassword ? 'Starting password' : 'Set'}</td>
      <td>{new Date(user.createdAt).toLocaleDateString(undefined, { dateStyle: 'medium' })}</td>
    </tr>
  )
}

function accessSummary(user: User, libraries: Library[] | undefined) {
  if (user.role === 'admin' || user.allLibraries) return 'All'
  if (user.libraryIds.length === 0) return 'None'
  const names = libraries?.filter((l) => user.libraryIds.includes(l.id)).map((l) => l.name)
  return names?.join(', ') ?? `${user.libraryIds.length}`
}

function AddUserForm() {
  const create = useCreateUser()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [admin, setAdmin] = useState(false)

  const submit = (e: FormEvent) => {
    e.preventDefault()
    create.mutate(
      { username, password, role: admin ? 'admin' : 'user' },
      {
        onSuccess: () => {
          setUsername('')
          setPassword('')
          setAdmin(false)
        },
      },
    )
  }

  return (
    <form onSubmit={submit} className="form">
      <h2>Add a user</h2>
      <label>
        Username
        <input
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          autoComplete="off"
          pattern="[a-zA-Z0-9._\-]{3,32}"
          required
        />
        <small className="muted">3 to 32 letters, digits, ".", "_" or "-".</small>
      </label>
      <label>
        Starting password
        <input
          type="password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          autoComplete="new-password"
          minLength={8}
          required
        />
        <small className="muted">They'll pick their own password after logging in.</small>
      </label>
      <label className="checkbox">
        <input type="checkbox" checked={admin} onChange={(e) => setAdmin(e.target.checked)} /> Admin (can manage
        libraries, uploads and users)
      </label>
      {create.isError && <p className="error">{create.error.message}</p>}
      {create.isSuccess && <p className="muted">Added {create.data.username}.</p>}
      <button type="submit" className="primary" disabled={create.isPending}>
        Add user
      </button>
    </form>
  )
}
