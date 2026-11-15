pipeline {
  agent any

  options {
    timestamps()
    disableConcurrentBuilds()
    timeout(time: 30, unit: 'MINUTES')
    buildDiscarder(logRotator(numToKeepStr: '20'))
  }

  environment {
    REGISTRY  = 'registry.example.com/potok'
    IMAGE_TAG = "${env.GIT_COMMIT.take(8)}"
    GO_IMAGE   = 'golang:1.27-alpine'
    NODE_IMAGE = 'node:22-alpine'
  }

  stages {
    stage('Проверка и тесты') {
      parallel {
        stage('Go: анализ и тесты') {
          agent {
            docker {
              image "${GO_IMAGE}"
              args '-u root -v go-mod-cache:/go/pkg/mod'
              reuseNode true
            }
          }
          steps {
            sh 'apk add --no-cache ffmpeg >/dev/null'
            sh '''
              set -e
              for svc in pkg auth catalog gateway media; do
                echo "== $svc"
                cd "$WORKSPACE/services/$svc"
                test -z "$(gofmt -l .)"
                go vet ./...
                go test -count=1 ./...
              done
            '''
          }
        }
        stage('Web: анализ и сборка') {
          agent {
            docker {
              image "${NODE_IMAGE}"
              args '-u root'
              reuseNode true
            }
          }
          steps {
            dir('web') {
              sh 'npm ci'
              sh 'npm run lint'
              sh 'npm run build'
            }
          }
        }
      }
    }

    stage('Сборка образов') {
      steps {
        sh '''
          set -e
          for svc in auth catalog media gateway; do
            docker build -t "$REGISTRY/potok-$svc:$IMAGE_TAG" -f "services/$svc/Dockerfile" services
          done
          docker build -t "$REGISTRY/potok-web:$IMAGE_TAG" web
        '''
      }
    }

    stage('Публикация образов') {
      when { branch 'main' }
      steps {
        withCredentials([usernamePassword(credentialsId: 'registry-credentials',
                                          usernameVariable: 'REGISTRY_USER',
                                          passwordVariable: 'REGISTRY_PASSWORD')]) {
          sh '''
            set -e
            echo "$REGISTRY_PASSWORD" | docker login "${REGISTRY%%/*}" -u "$REGISTRY_USER" --password-stdin
            for image in auth catalog media gateway web; do
              docker push "$REGISTRY/potok-$image:$IMAGE_TAG"
            done
          '''
        }
      }
    }

    stage('Развёртывание') {
      when { branch 'main' }
      steps {
        withCredentials([file(credentialsId: 'kubeconfig-potok', variable: 'KUBECONFIG')]) {
          sh '''
            set -e
            # Манифесты ссылаются на локальные образы potok-<сервис>:latest;
            # при развёртывании ссылки заменяются на образы этой сборки в реестре.
            kubectl kustomize deploy/k8s \
              | sed -E "s|image: potok-([a-z]+):latest|image: $REGISTRY/potok-\\1:$IMAGE_TAG|" \
              | kubectl apply -f -
            # Постепенное обновление: конвейер завершается успехом только после готовности новых подов.
            for d in auth catalog media gateway web; do
              kubectl -n potok rollout status "deployment/$d" --timeout=300s
            done
          '''
        }
      }
    }
  }

  post {
    always {
      sh 'docker logout "${REGISTRY%%/*}" || true'
      cleanWs()
    }
    failure {
      echo 'Сборка не прошла: развёртывание не выполнялось, в кластере осталась предыдущая версия.'
    }
  }
}
