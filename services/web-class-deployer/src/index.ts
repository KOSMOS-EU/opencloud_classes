import { useGettext } from 'vue3-gettext'
import {
  ApplicationInformation,
  ActionExtension,
  defineWebApplication,
  FileAction,
  FileActionOptions,
  useLoadingService,
  useMessages,
  useModals,
  useAuthStore
} from '@opencloud-eu/web-pkg'
import { computed, reactive } from 'vue'
import ShareWithClassModal from './components/ShareWithClassModal.vue'
import ShareThemaModal from './components/ShareThemaModal.vue'

const applicationId = 'classes'

interface QuizOption {
  text: string
  correct: boolean
}

interface QuizQuestion {
  id: number
  text: string
  type: string
  options?: QuizOption[]
  solution?: string
}

interface QuizInfo {
  file: string
  type: string
  title: string
  passingScore?: number
  author?: string
  subject?: string
  gradeLevel?: string
  questions?: QuizQuestion[]
}

interface PreviewResponse {
  classFile: string
  classFromSpace?: boolean
  availableClasses?: string[]
  students: string[]
  studentCount: number
  suggestedTaskName: string
  quizzes?: QuizInfo[]
}

export default defineWebApplication({
  setup({ applicationConfig }) {
    const { $gettext } = useGettext()
    const loadingService = useLoadingService()
    const { showMessage, showErrorMessage } = useMessages()
    const { dispatchModal } = useModals()
    const authStore = useAuthStore()

    const classesApiUrl = applicationConfig?.classesApiUrl
    if (!classesApiUrl) {
      console.error('[classes] classesApiUrl nicht konfiguriert! applicationConfig:', JSON.stringify(applicationConfig))
    }

    const classesApiFetch = async (endpoint: string, body: object): Promise<any> => {
      if (!classesApiUrl) {
        throw new Error('Classes API nicht konfiguriert. In apps.yaml fehlt: classes.config.classesApiUrl')
      }
      const url = `${classesApiUrl}${endpoint}`
      let response: Response
      try {
        response = await fetch(url, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'Authorization': `Bearer ${authStore.accessToken}`
          },
          body: JSON.stringify(body)
        })
      } catch (e: any) {
        throw new Error(`${url} nicht erreichbar: ${e.message}`)
      }
      if (!response.ok) {
        let errorMsg = `HTTP ${response.status}`
        try {
          const error = await response.json()
          errorMsg = error.error || error.message || errorMsg
        } catch { /* ignore */ }
        throw new Error(`${endpoint}: ${errorMsg}`)
      }
      return response.json()
    }

    const fetchPreview = async (storageId: string, resourcePath: string, classFile?: string): Promise<PreviewResponse> => {
      const body: any = { storage_id: storageId, resource_path: resourcePath }
      if (classFile) body.class_file = classFile
      return classesApiFetch('/preview', body)
    }

    const createShares = async (storageId: string, resourcePath: string, title: string, expirationHours: number, classFile?: string, readOnly?: boolean, quizzes?: QuizInfo[], enableScreencast?: boolean) => {
      return classesApiFetch('/share', {
        storage_id: storageId,
        resource_path: resourcePath,
        title,
        class_file: classFile || '',
        readonly: readOnly !== undefined ? readOnly : true,
        expiration_hours: expirationHours,
        quizzes: quizzes || [],
        enable_screencast: enableScreencast || false
      })
    }

    const shareThema = async (storageId: string, resourcePath: string, title: string, expirationHours: number, classFile?: string) => {
      return classesApiFetch('/share-thema', {
        storage_id: storageId,
        resource_path: resourcePath,
        title,
        class_file: classFile || '',
        expiration_hours: expirationHours
      })
    }

    const handler = async ({ resources }: FileActionOptions) => {
      const resource = resources[0]
      const storageId = resource.storageId || ''
      const resourcePath = resource.path

      try {
        const initialPreview = await fetchPreview(storageId, resourcePath)

        // Reactive preview that updates when class selection changes
        const preview = reactive({
          classFile: initialPreview.classFile || '',
          classFromSpace: initialPreview.classFromSpace || false,
          availableClasses: initialPreview.availableClasses || [],
          students: initialPreview.students || [],
          studentCount: initialPreview.studentCount || 0,
          suggestedTaskName: initialPreview.suggestedTaskName || '',
          quizzes: initialPreview.quizzes || []
        })

        const formState = reactive({
          taskName: preview.suggestedTaskName,
          selectedClass: preview.classFile || '',
          readOnly: true,
          expirationHours: 72,
          enableScreencast: false
        })

        // Re-fetch preview when class selection changes
        const onClassChanged = async (classFile: string) => {
          try {
            const updated = await fetchPreview(storageId, resourcePath, classFile)
            Object.assign(preview, updated)
            formState.taskName = updated.suggestedTaskName
          } catch (e: any) {
            showErrorMessage({ title: 'Fehler', desc: e.message, errors: [e] })
          }
        }

        dispatchModal({
          title: 'Verteile an Klasse',
          customComponent: ShareWithClassModal,
          customComponentAttrs: () => ({
            preview,
            formState,
            'onClass-changed': onClassChanged
          }),
          confirmText: 'Verteilen',
          onConfirm: async () => {
            try {
              const result = await createShares(storageId, resourcePath, formState.taskName, formState.expirationHours, formState.selectedClass, formState.readOnly, preview.quizzes, formState.enableScreencast)
              let desc = `${result.studentCount} Schüler können jetzt auf ihre Ordner zugreifen`
              if (preview.quizzes && preview.quizzes.length > 0) {
                desc += ` (${preview.quizzes.length} Quiz${preview.quizzes.length > 1 ? 'zes' : ''} verknüpft)`
              }
              if (result.roomCode) {
                desc += ` - Screencast-Code: ${result.roomCode}`
              }
              showMessage({
                title: 'Erfolgreich verteilt',
                desc
              })
            } catch (error: any) {
              showErrorMessage({
                title: 'Fehler beim Verteilen',
                desc: error.message || String(error),
                errors: [error]
              })
              throw error // Re-throw to keep modal open
            }
          }
        })
      } catch (error: any) {
        showErrorMessage({
          title: 'Kann nicht an Klasse verteilen',
          desc: error.message || String(error),
          errors: [error]
        })
      }
    }

    // Handler for "Thema verteilen" — creates one shared link for all students
    const themaHandler = async ({ resources }: FileActionOptions) => {
      const resource = resources[0]
      const storageId = resource.storageId || ''
      const resourcePath = resource.path

      try {
        const initialPreview = await fetchPreview(storageId, resourcePath)

        const preview = reactive({
          classFile: initialPreview.classFile || '',
          classFromSpace: initialPreview.classFromSpace || false,
          availableClasses: initialPreview.availableClasses || [],
          students: initialPreview.students || [],
          studentCount: initialPreview.studentCount || 0,
          suggestedTaskName: initialPreview.suggestedTaskName || '',
        })

        const formState = reactive({
          taskName: preview.suggestedTaskName,
          selectedClass: preview.classFile || '',
          expirationHours: 720
        })

        const onClassChanged = async (classFile: string) => {
          try {
            const updated = await fetchPreview(storageId, resourcePath, classFile)
            Object.assign(preview, updated)
            formState.taskName = updated.suggestedTaskName
          } catch (e: any) {
            showErrorMessage({ title: 'Fehler', desc: e.message, errors: [e] })
          }
        }

        dispatchModal({
          title: 'Lernthema verteilen',
          customComponent: ShareThemaModal,
          customComponentAttrs: () => ({
            preview,
            formState,
            'onClass-changed': onClassChanged
          }),
          confirmText: 'Verteilen',
          onConfirm: async () => {
            try {
              const result = await shareThema(storageId, resourcePath, formState.taskName, formState.expirationHours, formState.selectedClass)
              showMessage({
                title: 'Lernthema verteilt',
                desc: `${result.studentCount} Schüler sehen "${formState.taskName}" jetzt in ihrem Portal`
              })
            } catch (error: any) {
              showErrorMessage({
                title: 'Fehler beim Verteilen',
                desc: error.message || String(error),
                errors: [error]
              })
              throw error
            }
          }
        })
      } catch (error: any) {
        showErrorMessage({
          title: 'Kann Lernthema nicht verteilen',
          desc: error.message || String(error),
          errors: [error]
        })
      }
    }

    // App info - like ucm-viewer
    const appInfo: ApplicationInformation = {
      name: 'Classes',
      id: applicationId,
      icon: 'group',
      color: '#4CAF50'
    }

    const ext = computed(() => [
        {
          id: 'com.github.opencloud-eu.classes.share-with-class',
          type: 'action',
          extensionPointIds: ['global.files.context-actions'],
          action: {
            name: 'share-with-class',
            icon: 'group',
            category: 'secondary',
            label: () => $gettext('Verteile an Klasse'),
            handler: (args: FileActionOptions) => loadingService.addTask(() => handler(args)),
            isVisible: ({ resources }: FileActionOptions) => {
              if (resources.length !== 1) return false
              return resources[0].isFolder === true
            },
            componentType: 'button',
            class: 'oc-files-actions-share-with-class'
          }
        },
        {
          id: 'com.github.opencloud-eu.classes.share-thema',
          type: 'action',
          extensionPointIds: ['global.files.context-actions'],
          action: {
            name: 'share-thema',
            icon: 'book-open',
            category: 'secondary',
            label: () => $gettext('Thema verteilen'),
            handler: (args: FileActionOptions) => loadingService.addTask(() => themaHandler(args)),
            isVisible: ({ resources }: FileActionOptions) => {
              if (resources.length !== 1) return false
              const resource = resources[0]
              if (!resource.isFolder) return false
              // Visible on leaf folders (oy.ftype with isLeaf schema, or legacy oy.app)
              const ftype = (resource as any).extraProps?.['oc:oy.ftype']
              const app = (resource as any).extraProps?.['oc:oy.app']
              return !!ftype || !!app
            },
            componentType: 'button',
            class: 'oc-files-actions-share-thema'
          }
        }
    ])
    return {
      appInfo,
      extensions: ext
    }
  }
})
