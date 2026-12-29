import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:mobile_app/core/widgets/app_empty_view.dart';
import 'package:mobile_app/core/widgets/app_error_view.dart';
import 'package:mobile_app/core/widgets/app_loading_view.dart';
import 'package:mobile_app/core/widgets/app_mobile_header.dart';
import 'package:mobile_app/core/widgets/app_secondary_button.dart';
import 'package:mobile_app/core/widgets/app_text_field.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_surface.dart';
import 'package:mobile_app/features/articles/presentation/article_card.dart';
import 'package:mobile_app/features/articles/presentation/articles_cubit.dart';

class ArticlesPage extends StatelessWidget {
  const ArticlesPage({super.key});

  @override
  Widget build(BuildContext context) {
    final cubit = context.read<ArticlesCubit>();
    return Scaffold(
      appBar: const AppMobileHeader(title: 'Bài viết', showBack: true),
      body: HeritageSurface(
        child: SafeArea(
          child: RefreshIndicator(
            onRefresh: cubit.load,
            child: BlocBuilder<ArticlesCubit, ArticlesState>(
              builder: (context, state) => ListView(
                key: const Key('articles-list'),
                physics: const AlwaysScrollableScrollPhysics(),
                padding: const EdgeInsets.all(20),
                children: [
                  const Text('Câu chuyện, kiến thức và thông tin từ Gói Huế.'),
                  const SizedBox(height: 16),
                  AppTextField(
                    label: 'Tìm bài viết',
                    prefixIcon: Icons.search,
                    textInputAction: TextInputAction.search,
                    inputFormatters: [LengthLimitingTextInputFormatter(200)],
                    onSubmitted: cubit.search,
                  ),
                  const SizedBox(height: 20),
                  ..._content(cubit, state),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  List<Widget> _content(ArticlesCubit cubit, ArticlesState state) =>
      switch (state.status) {
        ArticlesStatus.loading => const [
          SizedBox(height: 200, child: AppLoadingView()),
        ],
        ArticlesStatus.failure => [
          AppErrorView(
            title: 'Chưa thể tải bài viết',
            message: state.message,
            onRetry: cubit.load,
          ),
        ],
        ArticlesStatus.ready when state.items.isEmpty => [
          AppEmptyView(
            title: state.query.isEmpty
                ? 'Chưa có bài viết'
                : 'Chưa có bài viết phù hợp',
            message: state.query.isEmpty
                ? 'Bài viết mới sẽ hiển thị tại đây.'
                : 'Hãy thử từ khóa khác hoặc quay lại sau.',
          ),
        ],
        ArticlesStatus.ready => [
          for (final article in state.items) ArticleCard(article: article),
          if (state.moreFailed)
            const Padding(
              padding: EdgeInsets.only(bottom: 12),
              child: Text(
                'Chưa thể tải thêm bài viết. Vui lòng thử lại.',
                textAlign: TextAlign.center,
              ),
            ),
          if (state.loadingMore)
            const AppLoadingView()
          else if (state.hasMore)
            AppSecondaryButton(
              label: 'Xem thêm bài viết',
              onPressed: cubit.loadMore,
            ),
        ],
      };
}
